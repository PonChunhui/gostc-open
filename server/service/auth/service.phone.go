package service

import "regexp"

// phoneRegexp 大陆11位手机号格式
var phoneRegexp = regexp.MustCompile(`^1\d{10}$`)
