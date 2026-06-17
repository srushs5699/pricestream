import { createClient } from 'graphql-ws';

const BACKEND = process.env.REACT_APP_BACKEND_URL || 'http://localhost:8080';
const WS_BACKEND = BACKEND.replace(/^http/, 'ws').replace(/^https/, 'wss');

// ── HTTP query/mutation ────────────────────────────────────────────────────────

export async function gqlFetch(query, variables = {}) {
  const res = await fetch(`${BACKEND}/graphql`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ query, variables }),
  });
  const json = await res.json();
  if (json.errors?.length) throw new Error(json.errors[0].message);
  return json.data;
}

// ── WebSocket subscription client ─────────────────────────────────────────────

let wsClient = null;

export function getWsClient() {
  if (!wsClient) {
    wsClient = createClient({
      url: `${WS_BACKEND}/ws`,
      connectionParams: {},
      retryAttempts: Infinity,
      shouldRetry: () => true,
    });
  }
  return wsClient;
}

export function subscribe(query, variables, onData, onError) {
  const client = getWsClient();
  const unsub = client.subscribe(
    { query, variables },
    {
      next: ({ data }) => onData(data),
      error: onError,
      complete: () => {},
    }
  );
  return unsub; // call to unsubscribe
}

// ── Queries ───────────────────────────────────────────────────────────────────

export const PRODUCTS_QUERY = `
  query GetProducts {
    products {
      id name category currentPrice originalPrice
      priceChange priceChangePercent movingAverage signal lastUpdated
    }
  }
`;

export const PRICE_HISTORY_QUERY = `
  query GetHistory($productId: String!) {
    priceHistory(productId: $productId) {
      timestamp price
    }
  }
`;

export const SIGNALS_QUERY = `
  query GetSignals($limit: Int) {
    signals(limit: $limit) {
      id productId productName triggerPrice movingAverage dropPercent triggeredAt
    }
  }
`;

export const WATCHLIST_QUERY = `
  query GetWatchlist($userId: String!) {
    watchlist(userId: $userId) {
      id name category currentPrice priceChangePercent signal
    }
  }
`;

export const ADD_WATCHLIST_MUTATION = `
  mutation AddToWatchlist($userId: String!, $productId: String!, $threshold: Float!) {
    addToWatchlist(userId: $userId, productId: $productId, threshold: $threshold) {
      productId userId threshold addedAt
    }
  }
`;

export const REMOVE_WATCHLIST_MUTATION = `
  mutation RemoveFromWatchlist($userId: String!, $productId: String!) {
    removeFromWatchlist(userId: $userId, productId: $productId)
  }
`;

// ── Subscriptions ─────────────────────────────────────────────────────────────

export const PRICE_SUBSCRIPTION = `
  subscription OnPriceUpdated {
    priceUpdated {
      id name category currentPrice originalPrice
      priceChange priceChangePercent movingAverage signal lastUpdated
    }
  }
`;

export const SIGNAL_SUBSCRIPTION = `
  subscription OnSignalFired {
    signalFired {
      id productId productName triggerPrice movingAverage dropPercent triggeredAt
    }
  }
`;
