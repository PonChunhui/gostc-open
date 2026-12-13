import {h, ref} from "vue";
import {NButton, NSpace, NTag} from "naive-ui";

export function generateTableColumns(
    update = (row) => {
    },
    remove = (row) => {
    },
) {
    return [
        {title: '流量', key: 'gb', width: 100, render: (row) => row.gb + ' GB'},
        {title: '售价(元)', key: 'price', width: 100, render: (row) => '¥' + Number(row.price).toFixed(2)},
        {
            title: '状态', width: 90, render(row) {
                return h(NTag, {size: 'small', type: row.status === 1 ? 'success' : 'default'}, {
                    default: () => row.status === 1 ? '上架' : '下架'
                })
            }
        },
        {title: '排序', key: 'indexValue', width: 80},
        {title: '备注', key: 'remark', ellipsis: {tooltip: true}, minWidth: 150},
        {title: '创建时间', key: 'createdAt', ellipsis: {tooltip: true}, width: 170},
        {
            title: '操作',
            key: 'operator',
            width: 130,
            render(row) {
                return h(NSpace, {size: 'small'}, {
                    default: () => [
                        h(NButton, {
                            size: 'small', type: 'success', quaternary: true,
                            onClick: () => update(row),
                        }, {default: () => '修改'}),
                        h(NButton, {
                            size: 'small', type: 'error', quaternary: true,
                            onClick: () => {
                                const loading = ref(false)
                                $dialog.warning({
                                    maskClosable: true,
                                    showIcon: true,
                                    title: '删除',
                                    content: '确认删除该档位吗? 已购流量包按购买时快照，不受影响。',
                                    negativeText: '取消',
                                    positiveText: '确认',
                                    negativeButtonProps: {focusable: false},
                                    loading: loading,
                                    positiveButtonProps: {type: 'error', focusable: false},
                                    async onPositiveClick() {
                                        try {
                                            loading.value = true
                                            await remove(row)
                                        } finally {
                                            loading.value = false
                                        }
                                    }
                                })
                            },
                        }, {default: () => '删除'}),
                    ]
                })
            }
        },
    ]
}
