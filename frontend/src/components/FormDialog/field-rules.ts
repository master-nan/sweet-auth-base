import type { TableField } from '@/api/services/sys-table'
import { SysTableFieldType } from '@/types/enum'
import { compareExactDecimal, getFieldControlType, isExactDecimalFieldType } from '@/utils/field-metadata'

// 判断值是否为空
const isValueEmpty = (val: any): boolean => {
  if (val === undefined || val === null) return true
  if (typeof val === 'string' && val.trim() === '') return true
  if (Array.isArray(val) && val.length === 0) return true
  if (typeof val === 'object' && Object.keys(val).length === 0) return true
  return false
}

// Keep the validation gate inside each rule so Quasar sees a stable rules array.
export function buildFieldRules(
  field: TableField,
  t: (key: string, params: Record<string, unknown>) => string,
  shouldSkip: () => boolean = () => false,
) {
  const rules: Array<(val: any) => boolean | string> = []

  const bindings = String(field.binding || '')
    .split(/[|,]/)
    .map((item) => item.trim())
    .filter(Boolean)

  const hasBinding = (name: string) =>
    bindings.some((item) => item === name || item.startsWith(name + '='))
  const getBindingValue = (name: string) => {
    const found = bindings.find((item) => item.startsWith(name + '='))
    return found ? found.slice(name.length + 1) : ''
  }

  // 必填验证（可空字段不强制必填）
  if (!field.is_null) {
    rules.push((val) => {
      if (shouldSkip()) return true
      return !isValueEmpty(val) || t('ui.cannotBeEmpty', { value1: field.field_name })
    })
  }

  // select / cascader 字段的值由选项决定，跳过数字格式校验
  const fieldInputType = getFieldControlType(field)
  const isSelectLike = fieldInputType === 'select' || fieldInputType === 'cascader'

  const isIntegerField =
    field.field_type === SysTableFieldType.BIGINT ||
    field.field_type === SysTableFieldType.INT ||
    field.field_type === SysTableFieldType.SMALLINT
  const isNumberField = isIntegerField || isExactDecimalFieldType(field.field_type)

  // 根据字段类型添加验证（select/cascader 跳过格式校验）
  if (!isSelectLike && isIntegerField) {
    rules.push((val) => {
      if (shouldSkip()) return true
      return (
        isValueEmpty(val) ||
        /^-?\d+$/.test(String(val)) ||
        t('ui.mustBeInteger', { value1: field.field_name })
      )
    })
  } else if (!isSelectLike && isExactDecimalFieldType(field.field_type)) {
    rules.push((val) => {
      if (shouldSkip()) return true
      if (isValueEmpty(val)) return true
      const match = String(val)
        .trim()
        .match(/^-?(\d+)(?:\.(\d+))?$/)
      if (!match) return t('ui.mustBeADecimalNumber', { value1: field.field_name })
      const integerDigits = match[1]!.replace(/^0+(?=\d)/, '').length
      const fractionalDigits = (match[2] || '').length
      const precision = Number(field.numeric_precision || 0)
      const scale = Number(field.numeric_scale || 0)
      if (fractionalDigits > scale)
        return t('ui.cannotHaveMoreThanDecimalPlaces', { value1: field.field_name, scale: scale })
      if (precision > 0 && integerDigits + fractionalDigits > precision) {
        return t('ui.totalDigitsCannotExceed', { value1: field.field_name, precision: precision })
      }
      return true
    })
  } else if (field.field_type === SysTableFieldType.VARCHAR) {
    rules.push((val) => {
      if (shouldSkip()) return true
      return (
        isValueEmpty(val) ||
        String(val).length <= field.field_length ||
        t('ui.valueLengthCannotExceed', { value1: field.field_name, value2: field.field_length })
      )
    })
  }

  if (!isSelectLike && field.field_type === SysTableFieldType.SMALLINT) {
    rules.push((val) => {
      if (shouldSkip() || isValueEmpty(val)) return true
      const value = Number(val)
      return (
        (value >= -32768 && value <= 32767) ||
        t('ui.valueMustBeSmallIntegerRange', { value1: field.field_name })
      )
    })
  }

  if (hasBinding('min')) {
    const minText = getBindingValue('min')
    const minVal = Number(minText)
    if (isExactDecimalFieldType(field.field_type)) {
      rules.push((val) => {
        if (shouldSkip() || isValueEmpty(val)) return true
        const comparison = compareExactDecimal(val, minText)
        return (
          comparison === null ||
          comparison >= 0 ||
          t('ui.valueCannotBeBelowMinimum', { value1: field.field_name, minText: minText })
        )
      })
    } else if (!Number.isNaN(minVal)) {
      rules.push((val) => {
        if (shouldSkip()) return true
        if (isValueEmpty(val)) return true
        return isNumberField
          ? Number(val) >= minVal ||
              t('ui.cannotBeLessThan', { value1: field.field_name, minVal: minVal })
          : String(val).length >= minVal ||
              t('ui.valueLengthCannotBeBelowMinimum', { value1: field.field_name, minVal: minVal })
      })
    }
  }

  if (hasBinding('max')) {
    const maxText = getBindingValue('max')
    const maxVal = Number(maxText)
    if (isExactDecimalFieldType(field.field_type)) {
      rules.push((val) => {
        if (shouldSkip() || isValueEmpty(val)) return true
        const comparison = compareExactDecimal(val, maxText)
        return (
          comparison === null ||
          comparison <= 0 ||
          t('ui.valueCannotExceedMaximum', { value1: field.field_name, maxText: maxText })
        )
      })
    } else if (!Number.isNaN(maxVal)) {
      rules.push((val) => {
        if (shouldSkip()) return true
        if (isValueEmpty(val)) return true
        return isNumberField
          ? Number(val) <= maxVal ||
              t('ui.cannotBeGreaterThan', { value1: field.field_name, maxVal: maxVal })
          : String(val).length <= maxVal ||
              t('ui.cannotExceed', { value1: field.field_name, maxVal: maxVal })
      })
    }
  }

  if (hasBinding('email')) {
    const emailReg = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
    rules.push((val) => {
      if (shouldSkip()) return true
      return (
        isValueEmpty(val) ||
        emailReg.test(String(val)) ||
        t('ui.formatIsIncorrect', { value1: field.field_name })
      )
    })
  }

  if (hasBinding('url')) {
    const urlReg = /^(https?:\/\/)?([\w-]+\.)+[\w-]+(\/[\w-./?%&=]*)?$/
    rules.push((val) => {
      if (shouldSkip()) return true
      return (
        isValueEmpty(val) ||
        urlReg.test(String(val)) ||
        t('ui.formatIsIncorrect', { value1: field.field_name })
      )
    })
  }

  if (hasBinding('phone') || hasBinding('mobile')) {
    const phoneReg = /^1\d{10}$/
    rules.push((val) => {
      if (shouldSkip()) return true
      return (
        isValueEmpty(val) ||
        phoneReg.test(String(val)) ||
        t('ui.formatIsIncorrect', { value1: field.field_name })
      )
    })
  }

  if (hasBinding('regex') || hasBinding('regexp')) {
    const rule = getBindingValue('regex') || getBindingValue('regexp')
    if (rule) {
      try {
        const reg = new RegExp(rule)
        rules.push((val) => {
          if (shouldSkip()) return true
          return (
            isValueEmpty(val) ||
            reg.test(String(val)) ||
            t('ui.formatIsIncorrect', { value1: field.field_name })
          )
        })
      } catch (error) {
        console.warn('无效的正则校验规则', error)
      }
    }
  }

  return rules
}
