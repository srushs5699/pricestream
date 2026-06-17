import { useState, useEffect, useCallback } from 'react';
import {
  gqlFetch, subscribe,
  PRODUCTS_QUERY, PRICE_SUBSCRIPTION, SIGNAL_SUBSCRIPTION,
  SIGNALS_QUERY,
} from '../lib/gql';

export function usePriceFeed() {
  const [products, setProducts] = useState({});       // keyed by id
  const [signals, setSignals] = useState([]);
  const [connected, setConnected] = useState(false);

  // Initial load
  useEffect(() => {
    gqlFetch(PRODUCTS_QUERY)
      .then(data => {
        const map = {};
        (data.products || []).forEach(p => { map[p.id] = p; });
        setProducts(map);
      })
      .catch(console.error);

    gqlFetch(SIGNALS_QUERY, { limit: 30 })
      .then(data => setSignals(data.signals || []))
      .catch(console.error);
  }, []);

  // Live price subscription
  useEffect(() => {
    const unsub = subscribe(
      PRICE_SUBSCRIPTION, {},
      (data) => {
        const p = data?.priceUpdated;
        if (!p) return;
        setConnected(true);
        setProducts(prev => ({ ...prev, [p.id]: p }));
      },
      (err) => {
        console.error('[ws] priceUpdated error:', err);
        setConnected(false);
      }
    );
    return () => unsub();
  }, []);

  // Live signal subscription
  useEffect(() => {
    const unsub = subscribe(
      SIGNAL_SUBSCRIPTION, {},
      (data) => {
        const s = data?.signalFired;
        if (!s) return;
        setSignals(prev => [s, ...prev].slice(0, 50));
      },
      console.error
    );
    return () => unsub();
  }, []);

  const productList = Object.values(products).sort((a, b) =>
    a.name.localeCompare(b.name)
  );

  return { products: productList, signals, connected };
}
