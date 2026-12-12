import request from "../../request/index.js";

const baseUrl = '/v1/admin/bill'

export const apiAdminBillPage = (data) => {
    return request.request({url: `${baseUrl}/page`, method: 'POST', data})
}
