export const protocols = [
    {label: 'TCP协议', value: 'tcp'},
    {label: 'KCP协议', value: 'kcp'},
    {label: 'QUIC协议', value: 'quic'},
    {label: 'WS协议', value: 'websocket'},
    {label: 'WSS协议', value: 'wss'},
]

// C：frp 内部 wire protocol（0.69+）。v2 控制通道 AEAD 加密、UDP 二进制编码；
// 节点 frps 自动识别，旧客户端（<0.69）连 v2 节点会失败，切换前确认客户端已升级。
export const wireProtocols = [
    {label: 'v1（默认，兼容旧客户端）', value: 'v1'},
    {label: 'v2（控制通道加密）', value: 'v2'},
]