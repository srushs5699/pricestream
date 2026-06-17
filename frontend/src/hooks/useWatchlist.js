import { useState, useEffect, useCallback } from 'react';
import { gqlFetch, ADD_WATCHLIST_MUTATION, REMOVE_WATCHLIST_MUTATION, WATCHLIST_QUERY } from '../lib/gql';

export function useWatchlist(userId) {
  const [watchlistIds, setWatchlistIds] = useState(new Set());
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!userId) return;
    gqlFetch(WATCHLIST_QUERY, { userId })
      .then(data => {
        const ids = new Set((data.watchlist || []).map(p => p.id));
        setWatchlistIds(ids);
      })
      .catch(console.error);
  }, [userId]);

  const add = useCallback(async (productId, threshold = 5) => {
    setLoading(true);
    try {
      await gqlFetch(ADD_WATCHLIST_MUTATION, { userId, productId, threshold });
      setWatchlistIds(prev => new Set([...prev, productId]));
    } catch (e) {
      console.error(e);
    } finally {
      setLoading(false);
    }
  }, [userId]);

  const remove = useCallback(async (productId) => {
    setLoading(true);
    try {
      await gqlFetch(REMOVE_WATCHLIST_MUTATION, { userId, productId });
      setWatchlistIds(prev => {
        const next = new Set(prev);
        next.delete(productId);
        return next;
      });
    } catch (e) {
      console.error(e);
    } finally {
      setLoading(false);
    }
  }, [userId]);

  const toggle = useCallback((productId) => {
    if (watchlistIds.has(productId)) remove(productId);
    else add(productId);
  }, [watchlistIds, add, remove]);

  return { watchlistIds, toggle, loading };
}
