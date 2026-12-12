import {h} from "vue";
import {NTag} from "naive-ui";

const kindMap = {
  recharge: {type: 'success', text: '充值入账'},
  consume: {type: 'warning', text: '消费扣减'},
  refund: {type: 'info', text: '退款'},
  adjust: {type: 'default', text: '管理员调整'},
}

const fmtSigned = (v) => {
    const n = Number(v || 0)
    return (n < 0 ? '-¥' : '+¥') + Math.abs(n).toFixed(2)
}
const fmtAmount = (v) => '¥' + Number(v || 0).toFixed(2)

export function generateTableColumns() {
    return [
        {title: '用户', key: 'account', ellipsis: {tooltip: true}, width: 110},
        {
            title: '类型', width: 100, render(row) {
                const m = kindMap[row.kind] || {type: 'default', text: row.kind}
                return h(NTag, {size: 'small', type: m.type}, {default: () => m.text})
            }
        },
        {
            title: '变动金额', width: 110, align: 'right', render(row) {
                const neg = Number(row.amount) < 0
                return h('span', {style: {color: neg ? '#d03050' : '#18a058', fontWeight: 500}}, fmtSigned(row.amount))
            }
        },
        {title: '变动后余额', key: 'balanceAfter', width: 110, align: 'right', render: (row) => fmtAmount(row.balanceAfter)},
        {title: '关联订单', key: 'orderCode', ellipsis: {tooltip: true}, width: 280, render: (row) => row.orderCode || '—'},
        {title: '备注', key: 'remark', ellipsis: {tooltip: true}, minWidth: 180},
        {title: '时间', key: 'createdAt', width: 160},
    ]
}
