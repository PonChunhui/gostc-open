import request from "../../request/index.js";

const baseUrl = '/v1/normal/traffic-pack'

export const apiNormalTrafficList = (data) => {
    return request.request({url: `${baseUrl}/list`, method: 'POST', data})
}

export const apiNormalTrafficBuyPoints = (data) => {
    return request.request({url: `${baseUrl}/buy-points`, method: 'POST', data})
}
