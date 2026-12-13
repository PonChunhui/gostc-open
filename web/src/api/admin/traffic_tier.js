import request from "../../request/index.js";

const baseUrl = '/v1/admin/traffic-tier'

export const apiAdminTrafficTierPage = (data) => {
    return request.request({url: `${baseUrl}/page`, method: 'POST', data})
}

export const apiAdminTrafficTierCreate = (data) => {
    return request.request({url: `${baseUrl}/create`, method: 'POST', data})
}

export const apiAdminTrafficTierUpdate = (data) => {
    return request.request({url: `${baseUrl}/update`, method: 'POST', data})
}

export const apiAdminTrafficTierDelete = (data) => {
    return request.request({url: `${baseUrl}/delete`, method: 'POST', data})
}
