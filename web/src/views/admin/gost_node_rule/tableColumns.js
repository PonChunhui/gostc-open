import {h, ref} from "vue";
import {NButton, NSpace, NTag} from "naive-ui";

export function generateTableColumns(
    update = (row) => {
    },
    remove = (row) => {
    },
) {
    return [
        {title: '规则名称', key: 'name', ellipsis: {tooltip: true}, minWidth: 140},
        {
            title: '类型',
            width: 110,
            render(row) {
                if (row.builtin) {
                    return h(NTag, {size: 'small'}, {default: () => '内置'})
                }
                if (row.kind === 'exclusive_user') {
                    return h(NTag, {size: 'small', type: 'info'}, {default: () => '独享用户'})
                }
                return h(NTag, {size: 'small'}, {default: () => row.kind || '未知'})
            }
        },
        {
            title: '独享用户',
            width: 140,
            ellipsis: {tooltip: true},
            render(row) {
                return row.userAccount || row.userCode || '-'
            }
        },
        {title: '说明', key: 'description', ellipsis: {tooltip: true}, minWidth: 180},
        {
            title: '操作',
            key: 'operator',
            width: 134,
            render(row) {
                if (row.builtin) {
                    return h('span', {style: 'color: #999'}, '内置规则')
                }
                return h(NSpace, {}, {
                    default: () => [
                        generateUpdateButton(row, update),
                        generateDeleteButton(row, remove),
                    ]
                })
            }
        },
    ]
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
                content: '确认删除规则「' + row.name + '」吗?',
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