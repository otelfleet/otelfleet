export const apiBaseUrl = import.meta.env.VITE_API_BASE_URL || window.location.origin;

export function login() {
  const url = new URL('/auth/login', apiBaseUrl);
  url.searchParams.set('return_to', window.location.pathname + window.location.search + window.location.hash);
  window.location.assign(url.toString());
}

export async function logout() {
  const response = await fetch(new URL('/auth/logout', apiBaseUrl), {
    method: 'POST',
    credentials: 'include',
  });
  if (!response.ok && response.status !== 401) throw new Error('Could not sign out');
  window.location.assign(new URL("/auth/signed-out", apiBaseUrl).toString());
}
