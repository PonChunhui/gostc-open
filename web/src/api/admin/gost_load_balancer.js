import request from "../../request/index.js";

const baseUrl = '/v1/admin/gost/load/balancer'

export const apiAdminGostLoadBalancerPage = (data) => {
  return request.request({url: `${baseUrl}/page`, method: 'POST', data})
}

export const apiAdminGostLoadBalancerDetail = (data) => {
  return request.request({url: `${baseUrl}/detail`, method: 'POST', data})
}

export const apiAdminGostLoadBalancerUpdate = (data) => {
  return request.request({url: `${baseUrl}/update`, method: 'POST', data})
}

export const apiAdminGostLoadBalancerDelete = (data) => {
  return request.request({url: `${baseUrl}/delete`, method: 'POST', data})
}
