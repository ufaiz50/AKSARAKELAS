import axios, { type AxiosRequestConfig } from "axios";
import { API_BASE_URL, API_KEY, TOKEN_KEY } from "@/lib/constants";
import { auth } from "@/lib/auth";

type CustomAxiosRequestConfig = AxiosRequestConfig & {
  _retry?: boolean;
  _skipAuthRedirect?: boolean;
};

type RefreshResponse = {
  token?: string;
  access_token?: string;
  remember_me?: boolean;
};

export const api = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30_000,
  withCredentials: true,
  headers: {
    "Content-Type": "application/json",
    ...(API_KEY ? { "X-API-Key": API_KEY } : {}),
  },
});

let isRefreshing = false;
let refreshPromise: Promise<string | null> | null = null;
let isExitingImpersonation = false;

function refreshAccessToken(skipRedirect = false): Promise<string | null> {
  if (!isRefreshing || !refreshPromise) {
    isRefreshing = true;
    const config: CustomAxiosRequestConfig = { _skipAuthRedirect: skipRedirect };
    refreshPromise = api
      .post<RefreshResponse>("/refresh", {}, config)
      .then((res) => {
        const nextAccessToken = res.data.access_token ?? res.data.token ?? null;
        if (nextAccessToken) {
          const rememberMe =
            res.data.remember_me ??
            (localStorage.getItem(TOKEN_KEY) !== null || auth.getRememberMe());
          auth.setToken(nextAccessToken, rememberMe);
        }
        return nextAccessToken;
      })
      .catch(() => {
        if (!skipRedirect) {
          auth.clear();
          if (!window.location.pathname.startsWith("/login")) {
            window.location.href = "/login";
          }
        }
        return null;
      })
      .finally(() => {
        isRefreshing = false;
        refreshPromise = null;
      });
  }
  return refreshPromise;
}

export async function trySilentRefresh(): Promise<boolean> {
  if (typeof window === "undefined") return false;
  if (auth.isTokenSession()) return false;
  const refreshedToken = await refreshAccessToken(true);
  return Boolean(refreshedToken);
}

api.interceptors.request.use((config) => {
  if (typeof window !== "undefined") {
    const token = auth.getToken();
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
  }
  if (typeof FormData !== "undefined" && config.data instanceof FormData && config.headers) {
    delete config.headers["Content-Type"];
    if (typeof config.headers.delete === "function") {
      config.headers.delete("Content-Type");
    }
  }
  return config;
});

api.interceptors.response.use(
  (response) => response,
  async (error) => {
    if (typeof window === "undefined") {
      return Promise.reject(error);
    }

    const originalRequest = error?.config as CustomAxiosRequestConfig | undefined;
    const status = error?.response?.status;
    const requestUrl = originalRequest?.url ?? "";

    if (status === 401 && requestUrl.includes("/refresh")) {
      auth.clear();
      if (!originalRequest?._skipAuthRedirect && !window.location.pathname.startsWith("/login")) {
        window.location.href = "/login";
      }
      return Promise.reject(error);
    }

    if (
      requestUrl.includes("/login") ||
      requestUrl.includes("/logout") ||
      requestUrl.includes("/student-tokens/redeem")
    ) {
      return Promise.reject(error);
    }

    if (status === 401 && auth.isTokenSession()) {
      auth.clear();
      if (!window.location.pathname.startsWith("/join")) {
        window.location.href = "/join?expired=1";
      }
      return Promise.reject(error);
    }

    if (status === 401 && (isExitingImpersonation || auth.isImpersonating())) {
      if (!isExitingImpersonation) {
        isExitingImpersonation = true;
        const restored = auth.stopImpersonation();
        if (restored) {
          window.location.href = "/teachers";
        } else {
          auth.clear();
          if (!window.location.pathname.startsWith("/login")) window.location.href = "/login";
        }
      }
      return Promise.reject(error);
    }

    if (status === 401 && originalRequest && !originalRequest._retry) {
      originalRequest._retry = true;

      const refreshedAccessToken = await refreshAccessToken(false);
      if (refreshedAccessToken) {
        originalRequest.headers = originalRequest.headers ?? {};
        originalRequest.headers.Authorization = `Bearer ${refreshedAccessToken}`;
        return api(originalRequest);
      }

      if (!window.location.pathname.startsWith("/login")) {
        auth.clear();
        window.location.href = "/login";
      }
    }

    return Promise.reject(error);
  },
);
