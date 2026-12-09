import request from "../../request/index.js";

const baseUrl = '/v1/admin/review'

export const apiAdminReviewConfigPage = (data) => {
    return request.request({url: `${baseUrl}/config/page`, method: 'POST', data})
}

export const apiAdminReviewConfigCreate = (data) => {
    return request.request({url: `${baseUrl}/config/create`, method: 'POST', data})
}

export const apiAdminReviewConfigUpdate = (data) => {
    return request.request({url: `${baseUrl}/config/update`, method: 'POST', data})
}

export const apiAdminReviewConfigDelete = (data) => {
    return request.request({url: `${baseUrl}/config/delete`, method: 'POST', data})
}

export const apiAdminReviewHitPage = (data) => {
    return request.request({url: `${baseUrl}/hit/page`, method: 'POST', data})
}
