import {h, ref} from "vue";
import {NButton, NDropdown, NSpace, NTag, NTooltip} from "naive-ui";
import {flowFormat} from "../../../utils/flow.js";

export function generateTableColumns(
    update = (row) => {
    },
    remove = (row) => {
    },
    ban = (row) => {
    },
    unban = (row) => {
    },
    quota = (row) => {
    },
    detail = (row) => {
    },
) {
    return [
        {
            title: '账号',
            key: 'account',
            width: 170,
            ellipsis: {tooltip: true},
            render(row) {
                return h(NButton, {
                    text: true,
                    type: 'info',
                    focusable: false,
                    onClick() {
                        detail(row)
                    },
                }, {
                    default: () => row.account,
                })
            }
        },
        {title: '手机号', key: 'phone', ellipsis: {tooltip: true}, width: 150},
        {
            title: '角色',
            key: 'admin',
            width: 90,
            ellipsis: {tooltip: true},
            render(row) {
                return generateAdminTag(row)
            }
        },
        {
            title: '状态',
            key: 'status',
            width: 100,
            render(row) {
                return generateStatusTag(row)
            }
        },
        {title: '积分', key: 'amount', ellipsis: {tooltip: true}, width: 70},
        {
            title: '会员套餐',
            key: 'groupName',
            ellipsis: {tooltip: true},
            width: 160,
            render(row) {
                const tags = [h(NTag, {size: 'small', type: row.groupCode ? 'info' : ''}, {
                    default: () => row.groupName || '无套餐'
                })]
                if (row.hasQuota) {
                    tags.push(h(NTag, {size: 'small', type: 'warning'}, {
                        default: () => '自定义'
                    }))
                }
                return h(NSpace, {size: 4, wrap: false}, {default: () => tags})
            }
        },
        {
            title: '到期时间',
            key: 'groupExpAt',
            width: 168,
            render(row) {
                if (!row.groupExpAt) {
                    return h(NTag, {size: 'small'}, {
                        default: () => '永久'
                    })
                }
                if (row.prevGroupName) {
                    return h(NTooltip, {}, {
                        trigger: () => h('span', {}, row.groupExpAt),
                        default: () => `到期后回落：${row.prevGroupName}`
                    })
                }
                return row.groupExpAt
            }
        },
        {
            title: '流量(IN|OUT)',
            ellipsis: {tooltip: true},
            width: 130, render(row) {
                return flowFormat(row.inputBytes) + ' | ' + flowFormat(row.outputBytes);
            }
        },
        {title: '注册时间', key: 'createdAt', ellipsis: {tooltip: true}, width: 142},
        {title: '备注', key: 'remark', ellipsis: {tooltip: true}, width: 100},
        {
            title: '操作',
            key: 'operator',
            width: 110,
            fixed: 'right',
            render(row) {
                // 下拉式操作（对齐竞品列表的紧凑行高，避免多按钮换行）
                const items = [{label: '修改', key: 'update'}]
                if (row.admin !== 1) {
                    items.push({label: '配额', key: 'quota'})
                }
                items.push({label: row.status === 2 ? '解封' : '封禁', key: 'ban'})
                items.push({label: '删除', key: 'delete'})
                return h(NDropdown, {
                    trigger: 'click',
                    options: items,
                    onSelect(key) {
                        if (key === 'update') update(row)
                        else if (key === 'quota') quota(row)
                        else if (key === 'ban') row.status === 2 ? unban(row) : ban(row)
                        else if (key === 'delete') remove(row)
                    }
                }, {
                    default: () => h(NButton, {size: 'small', quaternary: true, focusable: false},
                        {default: () => '操作 ▾'})
                })
            }
        },
    ]
}

function generateStatusTag(row) {
    if (row.status === 2) {
        return h(NTooltip, {}, {
            trigger: () => h(NTag, {size: 'small', type: 'error'}, {
                default: () => '已封禁'
            }),
            default: () => row.banReason || '已被管理员封禁'
        })
    }
    return h(NTag, {size: 'small', type: 'success'}, {
        default: () => '正常'
    })
}

function generateQuotaButton(row, event) {
    if (row.admin === 1) {
        return null
    }
    return h(NButton, {
        size: 'small',
        type: 'info',
        onClick() {
            event(row)
        },
    }, {
        default: () => '配额',
    })
}

function generateBanButton(row, ban, unban) {
    if (row.admin === 1) {
        return null
    }
    if (row.status === 2) {
        return h(NButton, {
            size: 'small',
            type: 'success',
            onClick() {
                unban(row)
            },
        }, {
            default: () => '解封',
        })
    }
    return h(NButton, {
        size: 'small',
        type: 'warning',
        onClick() {
            ban(row)
        },
    }, {
        default: () => '封禁',
    })
}

function generateAdminTag(row) {
    return h(NTag, {
        size: 'small',
        type: row.admin === 1 ? 'success' : '',
    }, {
        default: () => row.admin === 1 ? '管理员' : '普通用户'
    })
}

function generateButtonGroup(...btn) {
    return h(NSpace, {}, {
        default: () => btn.filter(b => b)
    })
}

function generateUpdateButton(row, event) {
    return h(NButton, {
        size: 'small',
        type: 'success',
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
        onClick() {
            const loading = ref(false)
            $dialog.warning({
                maskClosable: true,
                closable: false,
                showIcon: true,
                title: '删除',
                content: '确认删除吗?',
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
