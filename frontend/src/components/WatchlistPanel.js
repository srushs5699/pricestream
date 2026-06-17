import React from 'react';

export function WatchlistPanel({ products, onToggleWatch, onSelect, selected }) {
  if (products.length === 0) {
    return (
      <div className="watchlist-empty">
        <div className="watchlist-empty-icon">☆</div>
        <div>No products on your watchlist yet.</div>
        <div className="watchlist-empty-sub">Click ☆ next to any product in the feed to track it.</div>
      </div>
    );
  }

  return (
    <div className="watchlist-panel">
      {products.map(p => {
        const up = p.priceChangePercent >= 0;
        const isSelected = selected?.id === p.id;
        return (
          <div
            key={p.id}
            className={`watchlist-card ${isSelected ? 'wl-selected' : ''} ${p.signal === 'BUY' ? 'wl-buy' : ''}`}
            onClick={() => onSelect(isSelected ? null : p)}
          >
            <div className="wl-card-top">
              <div className="wl-name" title={p.name}>{p.name}</div>
              <button
                className="watch-btn watch-active"
                onClick={e => { e.stopPropagation(); onToggleWatch(p.id); }}
                title="Remove from watchlist"
              >★</button>
            </div>
            <div className="wl-card-bottom">
              <span className="wl-price">${p.currentPrice.toFixed(2)}</span>
              <span className={`wl-change ${up ? 'pos' : 'neg'}`}>
                {up ? '+' : ''}{p.priceChangePercent.toFixed(2)}%
              </span>
              <span className={`sig-badge sig-${p.signal.toLowerCase()}`}>{p.signal}</span>
            </div>
          </div>
        );
      })}
    </div>
  );
}
