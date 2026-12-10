package service

import (
	"backend/internal/cache"
	"backend/internal/errors"
	"backend/model"
	"backend/repository"
	"context"
	"crypto/sha256"
	stderrors "errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

const passwordChangedAtFutureTolerance = 5 * time.Minute

// AuthApplicationService 编排登录、刷新、登出和Access Token认证，
// Credential校验、登录状态、Token生命周期与审计仍由各自安全边界负责。
type AuthApplicationService struct {
	users      repository.AuthenticationUserRepository
	configure  *SysConfigureService
	attempts   *cache.LoginAttemptCache
	tokens     *AuthTokenService
	sessions   *UserSessionService
	loginState *AuthLoginStateService
	audit      AuthAuditRecorder
	captcha    *CaptchaVerifier
	providers  map[AuthCredentialType]AuthCredentialProvider
	now        func() time.Time
}

func NewAuthApplicationService(
	users repository.AuthenticationUserRepository,
	configure *SysConfigureService,
	attempts *cache.LoginAttemptCache,
	tokens *AuthTokenService,
	sessions *UserSessionService,
	loginState *AuthLoginStateService,
	audit AuthAuditRecorder,
	captchaVerifier *CaptchaVerifier,
	password *PasswordCredentialProvider,
	sms *SMSCredentialProvider,
	dingTalk *DingTalkCredentialProvider,
) *AuthApplicationService {
	providers := map[AuthCredentialType]AuthCredentialProvider{}
	for _, provider := range []AuthCredentialProvider{password, sms, dingTalk} {
		providers[provider.Type()] = provider
	}
	return &AuthApplicationService{
		users: users, configure: configure, attempts: attempts, tokens: tokens, sessions: sessions,
		loginState: loginState, audit: audit, captcha: captchaVerifier,
		providers: providers, now: time.Now,
	}
}

func (s *AuthApplicationService) Authenticate(ctx context.Context, req AuthenticationRequest) (AuthenticationResult, error) {
	cfg, err := s.configure.Query()
	if err != nil {
		return AuthenticationResult{}, errors.WrapSystemError(err)
	}
	if req.Channel == AuthChannelAdminPassword && cfg.EnableCaptcha && !s.captcha.Verify(req.CaptchaID, req.Captcha) {
		if auditErr := s.record(ctx, req, CredentialVerification{Principal: req.Principal}, false, "captcha_invalid"); auditErr != nil {
			return AuthenticationResult{}, errors.WrapSystemError(auditErr)
		}
		return AuthenticationResult{}, errors.ErrCaptchaInvalid
	}
	provider, ok := s.providers[req.CredentialType]
	if !ok {
		return AuthenticationResult{}, errors.ErrAuthenticationFailed
	}
	verification, err := provider.Verify(ctx, req)
	if err != nil {
		_ = s.recordStatus(ctx, req, verification, false, "credential_dependency_failed", authAuditHTTPStatus(err))
		return AuthenticationResult{}, err
	}
	principalKey := authenticationAttemptKey(verification)
	lockPrincipal := principalKey
	locked, err := s.attempts.IsLocked(lockPrincipal)
	if err != nil {
		return AuthenticationResult{}, errors.WrapSystemError(err)
	}
	if !locked && verification.Identity.UserID > 0 && strings.TrimSpace(verification.Principal) != "" {
		lockPrincipal = verification.Principal
		locked, err = s.attempts.IsLocked(lockPrincipal)
		if err != nil {
			return AuthenticationResult{}, errors.WrapSystemError(err)
		}
	}
	if locked {
		return AuthenticationResult{}, s.rejectLockedLogin(ctx, req, verification, lockPrincipal)
	}
	if !verification.Verified || verification.Identity.UserID <= 0 {
		if req.CredentialType == AuthCredentialPassword {
			locked, err = s.attempts.RecordFailure(
				principalKey,
				cfg.PasswordErrorCount,
				time.Duration(cfg.PasswordLockMinutes)*time.Minute,
			)
			if err != nil {
				return AuthenticationResult{}, errors.WrapSystemError(err)
			}
		}
		if locked {
			return AuthenticationResult{}, s.rejectLockedLogin(ctx, req, verification, principalKey)
		}
		if auditErr := s.record(ctx, req, verification, false, "credential_invalid"); auditErr != nil {
			return AuthenticationResult{}, errors.WrapSystemError(auditErr)
		}
		return AuthenticationResult{}, errors.ErrAuthenticationFailed
	}
	user, err := s.users.FindAuthenticationByID(ctx, verification.Identity.UserID)
	if err != nil {
		if stderrors.Is(err, gorm.ErrRecordNotFound) {
			_ = s.record(ctx, req, verification, false, "account_not_runnable")
			return AuthenticationResult{}, errors.ErrAuthenticationFailed
		}
		return AuthenticationResult{}, errors.WrapSystemError(err)
	}
	if !user.State || user.Id == 0 {
		if auditErr := s.record(ctx, req, verification, false, "account_not_runnable"); auditErr != nil {
			return AuthenticationResult{}, errors.WrapSystemError(auditErr)
		}
		return AuthenticationResult{}, errors.ErrAuthenticationFailed
	}
	issuedAt := s.now().UTC()
	mustChange, reason := PasswordChangeRequirement(user, cfg, issuedAt)
	if req.CredentialType != AuthCredentialPassword && mustChange {
		if auditErr := s.record(ctx, req, verification, false, "password_change_required"); auditErr != nil {
			return AuthenticationResult{}, errors.WrapSystemError(auditErr)
		}
		return AuthenticationResult{}, errors.ErrAuthenticationFailed
	}
	if req.CredentialType == AuthCredentialPassword {
		allowed, err := s.attempts.CompleteSuccess(principalKey)
		if err != nil {
			return AuthenticationResult{}, errors.WrapSystemError(err)
		}
		if !allowed {
			return AuthenticationResult{}, s.rejectLockedLogin(ctx, req, verification, principalKey)
		}
	}
	pair, err := s.tokens.Issue(ctx, user.Id, issuedAt)
	if err != nil {
		_ = s.recordStatus(ctx, req, verification, false, "token_issue_failed", authAuditHTTPStatus(err))
		return AuthenticationResult{}, err
	}
	if err := s.loginState.RecordLogin(ctx, user.Id, pair.AccessToken, issuedAt); err != nil {
		s.tokens.RevokePair(pair)
		_ = s.recordStatus(ctx, req, verification, false, "login_state_failed", authAuditHTTPStatus(err))
		return AuthenticationResult{}, err
	}
	if s.sessions != nil {
		client := req.Client
		if client.Channel == "" {
			client.Channel = string(req.Channel)
		}
		if err := s.sessions.Open(ctx, user.Id, user.UserName, pair.SessionID, pair.IssuedAt, pair.IssuedAt.Add(authRefreshTokenTTL), client); err != nil {
			s.tokens.RevokePair(pair)
			s.closeIssuedSession(ctx, pair, "登录设备登记失败")
			_ = s.loginState.RollbackLogin(ctx, user.Id, pair.AccessToken)
			_ = s.recordStatus(ctx, req, verification, false, "session_record_failed", authAuditHTTPStatus(err))
			return AuthenticationResult{}, err
		}
	}
	if _, err := s.tokens.ValidateAccess(ctx, pair.AccessToken); err != nil {
		s.tokens.RevokePair(pair)
		s.closeIssuedSession(ctx, pair, "登录未完成")
		_ = s.loginState.RollbackLogin(ctx, user.Id, pair.AccessToken)
		_ = s.record(ctx, req, verification, false, "authentication_conflict")
		return AuthenticationResult{}, errors.ErrAuthenticationFailed
	}
	verification.Identity.Username = user.UserName
	if err := s.record(ctx, req, verification, true, "authentication_succeeded"); err != nil {
		s.tokens.RevokePair(pair)
		s.closeIssuedSession(ctx, pair, "登录审计写入失败")
		_ = s.loginState.RollbackLogin(ctx, user.Id, pair.AccessToken)
		return AuthenticationResult{}, errors.WrapSystemError(err)
	}
	return AuthenticationResult{
		AccessToken: pair.AccessToken, RefreshToken: pair.RefreshToken,
		MustChangePassword: mustChange, PasswordChangeReason: reason,
	}, nil
}

func (s *AuthApplicationService) Refresh(ctx context.Context, refreshToken string, clients ...UserSessionClient) (AuthenticationResult, error) {
	startedAt := s.now().UTC()
	claims, err := s.tokens.ValidateRefresh(ctx, refreshToken)
	if err != nil {
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh, ReasonCode: "refresh_invalid", HTTPStatus: authAuditHTTPStatus(err)})
		return AuthenticationResult{}, err
	}
	userID, _ := strconv.Atoi(claims.ID)
	user, err := s.users.FindAuthenticationByID(ctx, userID)
	if err != nil || user.Id == 0 || !user.State {
		if err != nil && !stderrors.Is(err, gorm.ErrRecordNotFound) {
			return AuthenticationResult{}, errors.WrapSystemError(err)
		}
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh, UserID: userID, ReasonCode: "account_not_runnable"})
		return AuthenticationResult{}, errors.ErrInvalidRefreshToken
	}
	locked, err := s.attempts.IsLocked(cache.UserLoginPrincipal(userID))
	if err != nil {
		return AuthenticationResult{}, errors.WrapSystemError(err)
	}
	if locked || TokenIssuedBeforePasswordChangeAt(claims.IssuedAt, user, startedAt) {
		reason := "account_locked"
		if !locked {
			reason = "password_changed"
		}
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh, UserID: userID, ReasonCode: reason})
		return AuthenticationResult{}, errors.ErrInvalidRefreshToken
	}
	cfg, err := s.configure.Query()
	if err != nil {
		return AuthenticationResult{}, errors.WrapSystemError(err)
	}
	if mustChange, _ := PasswordChangeRequirement(user, cfg, startedAt); mustChange {
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{
			Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh,
			UserID: userID, ReasonCode: "password_change_required",
		})
		return AuthenticationResult{}, errors.ErrPasswordChangeRequired
	}
	consumed, err := s.tokens.ConsumeRefresh(refreshToken, claims.ExpiresAt)
	if err != nil {
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh, UserID: userID, ReasonCode: "refresh_dependency_failed", HTTPStatus: authAuditHTTPStatus(err)})
		return AuthenticationResult{}, errors.WrapSystemError(err)
	}
	if !consumed {
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh, UserID: userID, ReasonCode: "refresh_reused"})
		return AuthenticationResult{}, errors.ErrInvalidRefreshToken
	}
	issuedAt := startedAt
	pair, err := s.tokens.IssueRefresh(ctx, userID, issuedAt, claims.SessionID)
	if err != nil {
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh, UserID: userID, ReasonCode: "token_issue_failed", HTTPStatus: authAuditHTTPStatus(err)})
		return AuthenticationResult{}, err
	}
	if err := s.loginState.RecordLogin(ctx, userID, pair.AccessToken, startedAt); err != nil {
		s.tokens.RevokePair(pair)
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh, UserID: userID, ReasonCode: "login_state_failed", HTTPStatus: authAuditHTTPStatus(err)})
		return AuthenticationResult{}, err
	}
	if s.sessions != nil {
		client := UserSessionClient{Channel: string(AuthChannelRefresh)}
		if len(clients) > 0 {
			client = clients[0]
			if client.Channel == "" {
				client.Channel = string(AuthChannelRefresh)
			}
		}
		if err := s.sessions.Touch(ctx, userID, user.UserName, pair.SessionID, startedAt, pair.IssuedAt.Add(authRefreshTokenTTL), client); err != nil {
			s.tokens.RevokePair(pair)
			s.closeIssuedSession(ctx, pair, "刷新设备记录失败")
			_ = s.loginState.RollbackLogin(ctx, userID, pair.AccessToken)
			_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh, UserID: userID, ReasonCode: "session_record_failed", HTTPStatus: authAuditHTTPStatus(err)})
			return AuthenticationResult{}, err
		}
	}
	// 在登录状态写入后关闭Logout与Refresh竞态：Logout会停用旧Token和新Token共享的Session。
	if _, err := s.tokens.ValidateAccess(ctx, pair.AccessToken); err != nil {
		s.tokens.RevokePair(pair)
		s.closeIssuedSession(ctx, pair, "刷新未完成")
		_ = s.loginState.RollbackLogin(ctx, userID, pair.AccessToken)
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh, UserID: userID, ReasonCode: "refresh_conflict"})
		return AuthenticationResult{}, errors.ErrInvalidRefreshToken
	}
	if err := s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelRefresh, CredentialType: AuthCredentialRefresh, Success: true, UserID: userID, ReasonCode: "refresh_succeeded"}); err != nil {
		s.tokens.RevokePair(pair)
		s.closeIssuedSession(ctx, pair, "刷新审计写入失败")
		_ = s.loginState.RollbackLogin(ctx, userID, pair.AccessToken)
		return AuthenticationResult{}, errors.WrapSystemError(err)
	}
	return AuthenticationResult{
		AccessToken: pair.AccessToken, RefreshToken: pair.RefreshToken,
	}, nil
}

func (s *AuthApplicationService) Logout(ctx context.Context, accessToken string) error {
	claims, err := s.tokens.ParseForLogout(accessToken)
	if err != nil {
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelLogout, CredentialType: AuthCredentialAccess, ReasonCode: "logout_token_invalid", HTTPStatus: authAuditHTTPStatus(err)})
		return err
	}
	userID, err := s.tokens.RevokeAccessAndSession(accessToken)
	if err != nil {
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelLogout, CredentialType: AuthCredentialAccess, ReasonCode: "logout_token_invalid", HTTPStatus: authAuditHTTPStatus(err)})
		return err
	}
	if err := s.loginState.Logout(ctx, userID, accessToken); err != nil {
		_ = s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelLogout, CredentialType: AuthCredentialAccess, UserID: userID, ReasonCode: "login_state_failed", HTTPStatus: authAuditHTTPStatus(err)})
		return err
	}
	if s.sessions != nil {
		if err := s.sessions.Close(ctx, userID, claims.SessionID, model.UserSessionStatusLoggedOut, "用户主动退出"); err != nil {
			return err
		}
	}
	return s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelLogout, CredentialType: AuthCredentialAccess, Success: true, UserID: userID, ReasonCode: "logout_succeeded"})
}

// LogoutWithRefresh 供浏览器在 Access Token 已过期时使用 HttpOnly Refresh Cookie 退出。
func (s *AuthApplicationService) LogoutWithRefresh(ctx context.Context, refreshToken string) error {
	userID, sessionID, err := s.tokens.RevokeRefreshAndSession(refreshToken)
	if err != nil {
		return err
	}
	if s.sessions != nil {
		if err := s.sessions.Close(ctx, userID, sessionID, model.UserSessionStatusLoggedOut, "用户主动退出"); err != nil {
			return err
		}
	}
	return s.audit.RecordAuthEvent(ctx, AuthAuditEvent{Channel: AuthChannelLogout, CredentialType: AuthCredentialRefresh, Success: true, UserID: userID, ReasonCode: "logout_succeeded"})
}

func (s *AuthApplicationService) AuthenticateAccessToken(ctx context.Context, accessToken string) (AuthenticatedAccess, error) {
	claims, err := s.tokens.ValidateAccess(ctx, accessToken)
	if err != nil {
		return AuthenticatedAccess{}, err
	}
	userID, _ := strconv.Atoi(claims.ID)
	user, err := s.users.FindAuthenticationByID(ctx, userID)
	if err != nil {
		if stderrors.Is(err, gorm.ErrRecordNotFound) {
			return AuthenticatedAccess{}, errors.ErrUserNotLogin
		}
		return AuthenticatedAccess{}, errors.WrapSystemError(err)
	}
	if user.Id == 0 || !user.State {
		return AuthenticatedAccess{}, errors.ErrUserNotLogin
	}
	locked, err := s.attempts.IsLocked(cache.UserLoginPrincipal(userID))
	if err != nil {
		return AuthenticatedAccess{}, errors.WrapSystemError(err)
	}
	if locked {
		return AuthenticatedAccess{}, errors.ErrLoginLocked
	}
	if TokenIssuedBeforePasswordChangeAt(claims.IssuedAt, user, s.now().UTC()) {
		return AuthenticatedAccess{}, errors.ErrTokenExpired
	}
	cfg, err := s.configure.Query()
	if err != nil {
		return AuthenticatedAccess{}, errors.WrapSystemError(err)
	}
	mustChange, reason := PasswordChangeRequirement(user, cfg, s.now().UTC())
	return AuthenticatedAccess{
		User: user, Issued: claims.IssuedAt, ExpiresAt: claims.ExpiresAt,
		SessionID: claims.SessionID, TokenID: claims.TokenID,
		MustChangePassword: mustChange, PasswordChangeReason: reason,
	}, nil
}

func (s *AuthApplicationService) rejectLockedLogin(ctx context.Context, req AuthenticationRequest, verification CredentialVerification, lockPrincipal string) error {
	clientErr := errors.ErrAuthenticationFailed
	if req.CredentialType == AuthCredentialPassword {
		remaining, err := s.attempts.LockRemaining(lockPrincipal)
		if err != nil {
			return errors.WrapSystemError(err)
		}
		clientErr = errors.NewLoginLockedError(remaining)
	}
	if err := s.recordStatus(ctx, req, verification, false, "account_locked", authAuditHTTPStatus(clientErr)); err != nil {
		return errors.WrapSystemError(err)
	}
	return clientErr
}

func (s *AuthApplicationService) record(ctx context.Context, req AuthenticationRequest, verification CredentialVerification, success bool, reason string) error {
	return s.recordStatus(ctx, req, verification, success, reason, 0)
}

func (s *AuthApplicationService) recordStatus(ctx context.Context, req AuthenticationRequest, verification CredentialVerification, success bool, reason string, status int) error {
	return s.audit.RecordAuthEvent(ctx, AuthAuditEvent{
		Channel: req.Channel, CredentialType: req.CredentialType, Success: success,
		ReasonCode: reason, UserID: verification.Identity.UserID, Principal: verification.Principal, HTTPStatus: status,
	})
}

func authAuditHTTPStatus(err error) int {
	switch errors.KindOf(err) {
	case errors.KindInvalidArgument:
		return http.StatusBadRequest
	case errors.KindUnauthenticated:
		return http.StatusUnauthorized
	case errors.KindForbidden:
		return http.StatusForbidden
	case errors.KindRateLimited:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

func authenticationAttemptKey(verification CredentialVerification) string {
	if verification.Identity.UserID > 0 {
		return cache.UserLoginPrincipal(verification.Identity.UserID)
	}
	normalized := strings.ToLower(strings.TrimSpace(verification.Principal))
	sum := sha256.Sum256([]byte(normalized))
	return fmt.Sprintf("principal:sha256:%x", sum[:16])
}

func TokenIssuedBeforePasswordChangeAt(issuedAt time.Time, user model.SysUser, now time.Time) bool {
	if user.PasswordChangedAt == nil || time.Time(*user.PasswordChangedAt).IsZero() {
		return false
	}
	changedAt := time.Time(*user.PasswordChangedAt)
	if changedAt.After(now.Add(passwordChangedAtFutureTolerance)) {
		return false
	}
	return issuedAt.UTC().Truncate(time.Second).Before(changedAt.UTC().Truncate(time.Second))
}

func (s *AuthApplicationService) closeIssuedSession(ctx context.Context, pair AuthTokenPair, reason string) {
	if s.sessions != nil {
		_ = s.sessions.Close(ctx, pair.UserID, pair.SessionID, model.UserSessionStatusLoggedOut, reason)
	}
}
