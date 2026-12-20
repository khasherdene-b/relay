// Thin client for Relay's /v1 API. Adds the API key when one is set.
const KEY_STORAGE = "relay.apikey";

export const apiKey = {
  get: () => sessionStorage.getItem(KEY_STORAGE) ?? "",
  set: (value) => sessionStorage.setItem(KEY_STORAGE, value),
};

export class ApiError extends Error {
  constructor(status, detail) {
    super(detail);
    this.status = status;
  }
}

async function request(path, init = {}) {
  const headers = new Headers(init.headers);
  const key = apiKey.get();
  if (key) headers.set("Authorization", `Bearer ${key}`);
  const res = await fetch(path, { ...init, headers, cache: "no-store" });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(res.status, data.detail ?? `The API answered ${res.status}.`);
  return { status: res.status, data };
}

export const api = {
  config: () => request("/console/config").then((r) => r.data),
  stats: () => request("/v1/stats").then((r) => r.data),
  recent: (limit) => request(`/v1/jobs?limit=${limit}`).then((r) => r.data),
  total: (account) => request(`/v1/accounts/${encodeURIComponent(account)}/total`).then((r) => r.data),
  createJob: (key, body) =>
    request("/v1/jobs", {
      method: "POST",
      headers: { "Content-Type": "application/json", "Idempotency-Key": key },
      body: JSON.stringify(body),
    }),
};
