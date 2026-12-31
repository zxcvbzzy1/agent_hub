import http from '@/api/http'

/** 分组从用户当地的整点或零点开始，所以带上浏览器的时区。 */
export const getModelPerformance = (range) => http.get('/api/im/model-performance', {
  params: { range, utc_offset: -new Date().getTimezoneOffset() }, silent: true,
})
