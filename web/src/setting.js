export const naiveThemeOverrides = {
    common: {
        // 品牌主色族：主色 + 派生 hover/pressed/suppl，避免 naive 默认绿色系残留
        primaryColor: '#2299ddFF',
        primaryColorHover: '#38a3e6FF',
        primaryColorPressed: '#1b87c9FF',
        primaryColorSuppl: '#38a3e6FF',
        // info 族对齐主色（仪表盘等大量 type="info" 元素与主色一致）
        infoColor: '#2299ddFF',
        infoColorHover: '#38a3e6FF',
        infoColorPressed: '#1b87c9FF',
        infoColorSuppl: '#38a3e6FF',
        // 全站统一圆角：卡片/按钮/输入 8px，小元素 6px
        borderRadius: '8px',
        borderRadiusSmall: '6px',
    }
}
