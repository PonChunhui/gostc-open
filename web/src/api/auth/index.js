import request from "../../request/index.js"

const baseUrl = '/v1/auth'

// 登录
export const apiAuthLogin = (data) => {
    return request.request({
        url: `${baseUrl}/login`,
        method: 'POST',
        data
    })
}

// 登录
export const apiAuthLoginOtp = (data) => {
    return request.request({
        url: `${baseUrl}/loginOtp`,
        method: 'POST',
        data
    })
}

// 注册
export const apiAuthRegister = (data) => {
    return request.request({
        url: `${baseUrl}/register`,
        method: 'POST',
        data
    })
}

// 修改密码
export const apiAuthPassword = (data) => {
    return request.request({
        url: `${baseUrl}/password`,
        method: 'POST',
        data
    })
}

// 获取验证码
export const apiAuthCaptcha = () => {
    return request.request({
        url: `${baseUrl}/captcha?timestamp=${new Date().getTime()}`,
        method: 'POST'
    })
}

// 用户信息
export const apiAuthUserInfo = () => {
    return request.request({
        url: `${baseUrl}/userInfo`,
        method: 'POST'
    })
}

// 签到
export const apiAuthUserCheckin = () => {
    return request.request({
        url: `${baseUrl}/checkin`,
        method: 'POST'
    })
}

// 兑换卡密
export const apiAuthCdkRedeem = (data) => {
    return request.request({
        url: `${baseUrl}/cdk`,
        method: 'POST',
        data
    })
}

// 续期
export const apiAuthRenew = () => {
    return request.request({
        url: `${baseUrl}/renew`,
        method: 'POST'
    })
}

// 生成二步验证二维码
export const apiAuthGenOtp = () => {
    return request.request({
        url: `${baseUrl}/genOtp`,
        method: 'POST'
    })
}

// 开启二步验证
export const apiAuthOpenOtp = (data) => {
    return request.request({
        url: `${baseUrl}/openOtp`,
        method: 'POST',
        data
    })
}

// 关闭二步验证
export const apiAuthCloseOtp = (data) => {
    return request.request({
        url: `${baseUrl}/closeOtp`,
        method: 'POST',
        data
    })
}

// 发送注册邮箱验证码
export const apiAuthGenRegisterEmailCode = (data) => {
    return request.request({
        url: `${baseUrl}/genRegisterEmailCode`,
        method: 'POST',
        data
    })
}

// 发送重置密码邮箱验证码
export const apiAuthGenResetPwdEmailCode = (data) => {
    return request.request({
        url: `${baseUrl}/genResetPwdEmailCode`,
        method: 'POST',
        data
    })
}

// 重置密码
export const apiAuthResetPwd = (data) => {
    return request.request({
        url: `${baseUrl}/resetPwd`,
        method: 'POST',
        data
    })
}


// 发送绑定邮箱验证码
export const apiAuthGenBindEmailCode = (data) => {
    return request.request({
        url: `${baseUrl}/genBindEmailCode`,
        method: 'POST',
        data
    })
}

// 绑定邮箱
export const apiAuthBindEmail = (data) => {
    return request.request({
        url: `${baseUrl}/bindEmail`,
        method: 'POST',
        data
    })
}

// 解绑邮箱
export const apiAuthUnBindEmail = (data) => {
    return request.request({
        url: `${baseUrl}/unBindEmail`,
        method: 'POST',
        data
    })
}

// 发送注册短信验证码
export const apiAuthGenRegisterSmsCode = (data) => {
    return request.request({
        url: `${baseUrl}/genRegisterSmsCode`,
        method: 'POST',
        data
    })
}

// 发送短信登录验证码
export const apiAuthGenLoginSmsCode = (data) => {
    return request.request({
        url: `${baseUrl}/genLoginSmsCode`,
        method: 'POST',
        data
    })
}

// 短信验证码登录
export const apiAuthLoginSms = (data) => {
    return request.request({
        url: `${baseUrl}/loginSms`,
        method: 'POST',
        data
    })
}

// 发送绑定/更换手机号验证码
export const apiAuthGenBindPhoneCode = (data) => {
    return request.request({
        url: `${baseUrl}/genBindPhoneCode`,
        method: 'POST',
        data
    })
}

// 绑定/更换手机号
export const apiAuthBindPhone = (data) => {
    return request.request({
        url: `${baseUrl}/bindPhone`,
        method: 'POST',
        data
    })
}
