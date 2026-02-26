import type { LoaderFunction } from "@remix-run/node";
import { json } from "@remix-run/node";

export const loader: LoaderFunction = async ({ request }) => {
  try {
    const url = new URL(request.url);
    const page = url.searchParams.get("page");
    const limit = url.searchParams.get("limit");

    const backendUrl = new URL('http://localhost:3001/api/sessions');
    if (page) {
      backendUrl.searchParams.append('page', page);
    }
    if (limit) {
      backendUrl.searchParams.append('limit', limit);
    }

    const response = await fetch(backendUrl.toString());

    if (!response.ok) {
      throw new Error(`HTTP error! status: ${response.status}`);
    }

    const data = await response.json();
    return json(data);
  } catch (error) {
    console.error('Failed to fetch sessions:', error);
    return json({ sessions: [], total: 0 });
  }
};
