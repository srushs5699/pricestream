import { useState, useEffect } from 'react';
import { gqlFetch, PRICE_HISTORY_QUERY } from '../lib/gql';

export function usePriceHistory(productId) {
  const [history, setHistory] = useState([]);

  useEffect(() => {
    if (!productId) return;
    gqlFetch(PRICE_HISTORY_QUERY, { productId })
      .then(data => setHistory(data.priceHistory || []))
      .catch(console.error);
  }, [productId]);

  return history;
}
