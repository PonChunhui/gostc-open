import request from "../../request/index.js";

const baseUrl = '/v1/normal/gost/load/balancer'

export const apiNormalGostLoadBalancerCreate = (data) => {
  return request.request({url: `${baseUrl}/create`, method: 'POST', data})
}

export const apiNormalGostLoadBalancerPage = (data) => {
  return request.request({url: `${baseUrl}/page`, method: 'POST', data})
}

export const apiNormalGostLoadBalancerDetail = (data) => {
  return request.request({url: `${baseUrl}/detail`, method: 'POST', data})
}

export const apiNormalGostLoadBalancerUpdate = (data) => {
  return request.request({url: `${baseUrl}/update`, method: 'POST', data})
}

export const apiNormalGostLoadBalancerDelete = (data) => {
  return request.request({url: `${baseUrl}/delete`, method: 'POST', data})
}
