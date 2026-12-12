import request from "../../request/index.js";

const baseUrl = '/v1/admin/pay'

export const apiAdminPayPage = (data) => {
    return request.request({url: `${baseUrl}/page`, method: 'POST', data})
}

export const apiAdminPayRefund = (data) => {
    return request.request({url: `${baseUrl}/refund`, method: 'POST', data})
}
