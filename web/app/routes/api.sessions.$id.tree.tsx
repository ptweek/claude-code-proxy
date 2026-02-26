import type { LoaderFunction } from "@remix-run/node";
import { json } from "@remix-run/node";

export const loader: LoaderFunction = async ({ params }) => {
  try {
    const sessionId = params.id;
    if (!sessionId) {
      return json({ error: "Session ID is required" }, { status: 400 });
    }

    const backendUrl = new URL(`http://localhost:3001/api/sessions/${encodeURIComponent(sessionId)}/tree`);

    const response = await fetch(backendUrl.toString());

    if (!response.ok) {
      throw new Error(`HTTP error! status: ${response.status}`);
    }

    const data = await response.json();
    return json(data);
  } catch (error) {
    console.error('Failed to fetch session tree:', error);
    return json({ sessionId: "", roots: [] });
  }
};
