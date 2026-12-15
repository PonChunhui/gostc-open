import request from "../../request/index.js";

const baseUrl = '/v1/admin/system/config'

export const apiAdminSystemConfigBase = (data) => {
    return request.request({
        url: `${baseUrl}/base`,
        method: 'POST',
        data
    })
}

export const apiAdminSystemConfigGost = (data) => {
    return request.request({
        url: `${baseUrl}/gost`,
        method: 'POST',
        data
    })
}

export const apiAdminSystemConfigEmail = (data) => {
    return request.request({
        url: `${baseUrl}/email`,
        method: 'POST',
        data
    })
}

export const apiAdminSystemConfigEmailVerify = (data) => {
    return request.request({
        url: `${baseUrl}/emailVerify`,
        method: 'POST',
        data: data
    })
}

export const apiAdminSystemConfigSms = (data) => {
    return request.request({
        url: `${baseUrl}/sms`,
        method: 'POST',
        data
    })
}

export const apiAdminSystemConfigSmsVerify = (data) => {
    return request.request({
        url: `${baseUrl}/smsVerify`,
        method: 'POST',
        data
    })
}

export const apiAdminSystemConfigQuery = (data) => {
    return request.request({
        url: `${baseUrl}/query`,
        method: 'POST',
        data
    })
}

// 今日达到全局限速阈值的用户清单
export const apiAdminSystemConfigDailyLimitList = (data) => {
    return request.request({
        url: `${baseUrl}/dailyLimit/list`,
        method: 'POST',
        data
    })
}

// 解除/恢复某用户当日全局限速（action: release / revoke）
export const apiAdminSystemConfigDailyLimitRelease = (data) => {
    return request.request({
        url: `${baseUrl}/dailyLimit/release`,
        method: 'POST',
        data
    })
}

export const apiAdminSystemConfigDownload = (data) => {
    return request.request({
        url: `${baseUrl}/download`,
        method: 'POST',
        data
    })
}
