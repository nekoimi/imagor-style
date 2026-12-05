export class ApiError extends Error {
  constructor(
    message: string,
    public status: number
  ) {
    super(message)
  }
}

const tokenKey = 'imagor-style-token'
export function getToken() {
  return sessionStorage.getItem(tokenKey) || ''
}
export function setToken(token: string) {
  if (token) sessionStorage.setItem(tokenKey, token)
  else sessionStorage.removeItem(tokenKey)
}

export async function request(path: string, options: RequestInit = {}) {
  const headers = new Headers(options.headers)
  if (options.body) headers.set('Content-Type', 'application/json')
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  let response: Response
  try {
    response = await fetch(`/v1${path}`, { ...options, headers })
  } catch {
    throw new ApiError('无法连接服务，请检查后端是否启动。', 0)
  }
  if (response.status === 401 && token)
    window.dispatchEvent(new Event('session-expired'))
  return response
}

export async function api<T>(
  path: string,
  method = 'GET',
  body?: unknown
): Promise<T> {
  const response = await request(path, {
    method,
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  let result
  try {
    result = await response.json()
  } catch {
    throw new ApiError('服务暂不可用，请稍后重试。', response.status)
  }
  if (!response.ok || result.code !== 0)
    throw new ApiError(
      typeof result.error === 'string'
        ? result.error
        : result.msg || '操作失败',
      response.status
    )
  return result.data as T
}
