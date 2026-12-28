const API_BASE = import.meta.env.VITE_API_BASE_URL ?? "http://localhost:8080/api";

export type ApiResult<T> = {
  data?: T;
  error?: string;
  status?: number;
};

export async function api<T>(
  path: string,
  options: RequestInit = {},
  token?: string
): Promise<ApiResult<T>> {
  let response: Response;
  try {
    const headers = new Headers(options.headers);
    if (options.body && !headers.has("Content-Type")) headers.set("Content-Type", "application/json");
    if (token) headers.set("Authorization", `Bearer ${token}`);
    response = await fetch(`${API_BASE}${path}`, { ...options, headers });
  } catch {
    return { error: "Could not reach the server. Check your connection and try again." };
  }

  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    return { status: response.status, error: typeof payload.error === "string" ? payload.error : "Request failed" };
  }
  return { data: payload.data as T };
}

export async function downloadFile(path: string, token: string): Promise<ApiResult<Blob>> {
  try {
    const response = await fetch(`${API_BASE}${path}`, {
      headers: { Authorization: `Bearer ${token}` }
    });
    if (!response.ok) {
      const payload = await response.json().catch(() => ({}));
      return { status: response.status, error: typeof payload.error === "string" ? payload.error : "Download failed" };
    }
    return { data: await response.blob() };
  } catch {
    return { error: "Could not download the file. Check your connection and try again." };
  }
}
