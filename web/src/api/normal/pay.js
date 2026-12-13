import request from "../../request/index.js";

const baseUrl = '/v1/normal/pay'

export const apiNormalPayCreate = (data) => {
    return request.request({url: `${baseUrl}/create`, method: 'POST', data})
}

export const apiNormalPayQuery = (data) => {
    return request.request({url: `${baseUrl}/query`, method: 'POST', data})
}

export const apiNormalPayPage = (data) => {
    return request.request({url: `${baseUrl}/page`, method: 'POST', data})
}

export const apiNormalPayOptions = (data) => {
    return request.request({url: `${baseUrl}/options`, method: 'POST', data})
}

export const apiNormalPayBuyPlanPoints = (data) => {
    return request.request({url: `${baseUrl}/buy-plan-points`, method: 'POST', data})
}
