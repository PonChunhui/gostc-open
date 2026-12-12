import {h, ref} from "vue";
import {NButton, NSpace, NTag} from "naive-ui";

export function generateTableColumns(
    update = (row) => {
    },
    remove = (row) => {
    },
) {
    return [
        {title: '商品名称', key: 'name', ellipsis: {tooltip: true}, width: 160},
        {title: '目标用户组', key: 'groupName', ellipsis: {tooltip: true}, width: 130},
        {title: '售价(元)', key: 'price', width: 100},
        {
            title: '有效期', width: 100, render(row) {
                return row.durationDays > 0 ? row.durationDays + ' 天' : '永久'
            }
        },
        {
            title: '状态', width: 90, render(row) {
                return h(NTag, {size: 'small', type: row.status === 1 ? 'success' : 'default'}, {
                    default: () => row.status === 1 ? '上架' : '下架'
                })
            }
        },
        {title: '排序', key: 'indexValue', width: 80},
        {title: '备注', key: 'remark', ellipsis: {tooltip: true}, width: 150},
        {title: '创建时间', key: 'createdAt', ellipsis: {tooltip: true}, width: 190},
        {
            title: '操作',
            key: 'operator',
            width: 134,
            render(row) {
                return generateButtonGroup(
                    generateUpdateButton(row, update),
                    generateDeleteButton(row, remove),
                )
            }
        },
    ]
}

function generateButtonGroup(...btn) {
    return h(NSpace, {}, {
        default: () => [...btn]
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
                content: '确认删除该套餐商品吗? 存量订单按下单快照结算，不受影响。',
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
