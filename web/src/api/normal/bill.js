import request from "../../request/index.js";

const baseUrl = '/v1/normal/bill'

export const apiNormalBillPage = (data) => {
    return request.request({url: `${baseUrl}/page`, method: 'POST', data})
}
