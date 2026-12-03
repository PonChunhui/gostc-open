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

export const apiAdminSystemConfigDownload = (data) => {
    return request.request({
        url: `${baseUrl}/download`,
        method: 'POST',
        data
    })
}
