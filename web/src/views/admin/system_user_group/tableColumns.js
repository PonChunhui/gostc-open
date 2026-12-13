import {h, ref} from "vue";
import {NButton, NSpace, NTag} from "naive-ui";

export function generateTableColumns(
    update = (row) => {
    },
    remove = (row) => {
    },
    tiers = (row) => {
    },
) {
    return [
        {title: '套餐名称', key: 'name', ellipsis: {tooltip: true}, width: 150},
        {title: '排序', key: 'indexValue', width: 70},
        {
            title: '可用节点',
            ellipsis: {tooltip: true},
            width: 110,
            render(row) {
                const count = row.nodeCodes ? row.nodeCodes.split(',').filter(v => v).length : 0
                return h(NTag, {size: 'small', type: count ? 'info' : 'success'}, {
                    default: () => count ? count + ' 个节点' : '全部节点'
                })
            }
        },
        {
            title: '隧道上限',
            width: 90,
            render(row) {
                return row.tunnelLimit > 0 ? row.tunnelLimit + ' 条' : '不限'
            }
        },
        {
            title: '月流量',
            width: 90,
            render(row) {
                return row.monthTraffic > 0 ? row.monthTraffic + ' GB' : '不限'
            }
        },
        {
            title: '速率/并发',
            width: 110,
            render(row) {
                const speed = row.limiter > 0 ? row.limiter + ' Mbps' : '不限'
                const conc = row.rLimiter > 0 ? row.rLimiter : '不限'
                return `${speed} / ${conc}`
            }
        },
        {title: '用户数', key: 'userCount', width: 80},
        {title: '创建时间', key: 'createdAt', ellipsis: {tooltip: true}, width: 170},
        {
            title: '操作',
            key: 'operator',
            width: 200,
            render(row) {
                return generateButtonGroup(
                    generateTiersButton(row, tiers),
                    generateUpdateButton(row, update),
                    generateDeleteButton(row, remove),
                )
            }
        },
    ]
}

function generateButtonGroup(...btn) {
    return h(NSpace, {size: 'small'}, {
        default: () => [...btn]
    })
}

function generateTiersButton(row, event) {
    return h(NButton, {
        size: 'small',
        type: 'info',
        quaternary: true,
        onClick() {
            event(row)
        },
    }, {
        default: () => '时长档位',
    })
}

function generateUpdateButton(row, event) {
    return h(NButton, {
        size: 'small',
        type: 'success',
        quaternary: true,
        onClick() {
            event(row)
        },
    }, {
        default: () => '修改',
    })
}

function generateDeleteButton(row, event) {
    return h(NButton, {
        size: 'small',
        type: 'error',
        quaternary: true,
        onClick() {
            const loading = ref(false)
            $dialog.warning({
                maskClosable: true,
                closable: false,
                showIcon: true,
                title: '删除',
                content: '确认删除该会员套餐吗? 已购用户的权益快照不受影响，到期后回落默认组。',
                negativeText: '取消',
                positiveText: '确认',
                negativeButtonProps: {
                    focusable: false,
                },
                loading: loading,
                positiveButtonProps: {
                    type: 'error',
                    focusable: false,
                },
                async onNegativeClick() {

                },
                async onPositiveClick() {
                    try {
                        loading.value = true
                        await event(row)
                    } finally {
                        loading.value = false
                    }
                }
            })
        },
    }, {
        default: () => '删除',
    })
}
