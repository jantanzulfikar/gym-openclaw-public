const API_BASE = import.meta.env.VITE_API_BASE_URL || "";

export async function api(path, options = {}) {
  const token = localStorage.getItem("gym.adminToken");
  const headers = {
    "Content-Type": "application/json",
    ...(options.headers || {})
  };

  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }

  const response = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers
  });

  const body = await response.json().catch(() => ({}));
  if (!response.ok) {
    const error = new Error(body.error || "request_failed");
    Object.assign(error, body, { code: body.error || "request_failed" });
    throw error;
  }
  return body;
}
