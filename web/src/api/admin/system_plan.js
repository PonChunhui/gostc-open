import request from "../../request/index.js";

const baseUrl = '/v1/admin/system/plan'

export const apiAdminSystemPlanPage = (data) => {
    return request.request({url: `${baseUrl}/page`, method: 'POST', data})
}

export const apiAdminSystemPlanList = (data) => {
    return request.request({url: `${baseUrl}/list`, method: 'POST', data})
}

export const apiAdminSystemPlanCreate = (data) => {
    return request.request({url: `${baseUrl}/create`, method: 'POST', data})
}

export const apiAdminSystemPlanUpdate = (data) => {
    return request.request({url: `${baseUrl}/update`, method: 'POST', data})
}

export const apiAdminSystemPlanDelete = (data) => {
    return request.request({url: `${baseUrl}/delete`, method: 'POST', data})
}
