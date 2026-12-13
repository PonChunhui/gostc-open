import {h} from "vue";
import {NButton, NSpace, NTag} from "naive-ui";

const statusMap = {
  0: {type: 'warning', text: '待支付'},
  1: {type: 'success', text: '已支付'},
  2: {type: 'default', text: '已关闭'},
  3: {type: 'error', text: '失败'},
  4: {type: 'info', text: '已退款'},
}

const providerLabels = {sandbox: 'Sandbox', '0qpz': '零启支付', alipay: 'Alipay', wechat: 'WeChat', stripe: 'Stripe'}
const channelText = (c) => c === 'wxpay' ? '微信' : c === 'alipay' ? '支付宝' : ''
const fmtAmount = (v) => '¥' + Number(v || 0).toFixed(2)

export function generateTableColumns(refund = (row) => {}, detail = (row) => {}) {
    return [
        {title: '订单号', key: 'code', ellipsis: {tooltip: true}, width: 280},
        {title: '用户', key: 'account', ellipsis: {tooltip: true}, width: 110},
        {title: '标题', key: 'subject', ellipsis: {tooltip: true}, width: 160},
        {
            title: '类型', width: 90, render(row) {
                return row.kind === 'group' ? '会员套餐' : row.kind === 'traffic' ? '流量包' : '充值积分'
            }
        },
        {title: '金额', key: 'amount', width: 100, align: 'right', render: (row) => fmtAmount(row.amount)},
        {
            title: '渠道', key: 'provider', width: 140, ellipsis: {tooltip: true},
            render(row) {
                const label = providerLabels[row.provider] || row.provider
                const ch = channelText(row.channel)
                return ch ? `${label} · ${ch}` : label
            }
        },
        {
            title: '状态', width: 90, render(row) {
                const m = statusMap[row.status] || statusMap[0]
                return h(NTag, {size: 'small', type: m.type}, {default: () => m.text})
            }
        },
        {title: '交易号', key: 'tradeNo', ellipsis: {tooltip: true}, width: 220, render: (row) => row.tradeNo || '—'},
        {title: '支付时间', key: 'payAt', width: 150, render: (row) => row.payAt || '—'},
        {title: '创建时间', key: 'createdAt', width: 150},
        {
            title: '操作', key: 'operator', width: 130, fixed: 'right', render(row) {
                const btns = [
                    h(NButton, {
                        size: 'small', type: 'info', quaternary: true,
                        onClick: () => detail(row),
                    }, {default: () => '详情'})
                ]
                if (row.status === 1 && row.kind === 'recharge') {
                    btns.push(h(NButton, {
                        size: 'small', type: 'warning', quaternary: true,
                        onClick: () => refund(row),
                    }, {default: () => '退款'}))
                }
                return h(NSpace, {size: 'small'}, {default: () => btns})
            }
        },
    ]
}
