import React, { useState } from 'react';

const SIGNAL_CONFIG = {
  BUY:     { label: 'BUY',   cls: 'sig-buy' },
  WATCH:   { label: 'WATCH', cls: 'sig-watch' },
  NEUTRAL: { label: '—',     cls: 'sig-neutral' },
};

export function ProductTable({ products, watchlistIds, onToggleWatch, onSelect, selected }) {
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState('ALL'); // ALL | BUY | WATCH | WATCHLIST

  const filtered = products.filter(p => {
    const matchSearch = p.name.toLowerCase().includes(search.toLowerCase()) ||
      p.category.toLowerCase().includes(search.toLowerCase());
    const matchFilter =
      filter === 'ALL' ? true :
      filter === 'BUY' ? p.signal === 'BUY' :
      filter === 'WATCH' ? p.signal === 'WATCH' :
      filter === 'WATCHLIST' ? watchlistIds.has(p.id) : true;
    return matchSearch && matchFilter;
  });

  return (
    <div className="product-table-wrap">
      <div className="table-controls">
        <input
          className="search-input"
          placeholder="Search products…"
          value={search}
          onChange={e => setSearch(e.target.value)}
        />
        <div className="filter-group">
          {['ALL', 'BUY', 'WATCH', 'WATCHLIST'].map(f => (
            <button
              key={f}
              className={`filter-btn ${filter === f ? 'filter-active' : ''} ${f === 'BUY' ? 'filter-buy' : ''}`}
              onClick={() => setFilter(f)}
            >
              {f}
            </button>
          ))}
        </div>
      </div>

      <table className="product-table">
        <thead>
          <tr>
            <th>Product</th>
            <th>Category</th>
            <th className="num">Price</th>
            <th className="num">Change</th>
            <th className="num">30d MA</th>
            <th>Signal</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {filtered.length === 0 && (
            <tr><td colSpan={7} className="empty-row">No products match your filter.</td></tr>
          )}
          {filtered.map(p => {
            const sig = SIGNAL_CONFIG[p.signal] || SIGNAL_CONFIG.NEUTRAL;
            const isWatched = watchlistIds.has(p.id);
            const isSelected = selected?.id === p.id;
            const up = p.priceChange >= 0;

            return (
              <tr
                key={p.id}
                className={`product-row ${isSelected ? 'row-selected' : ''}`}
                onClick={() => onSelect(isSelected ? null : p)}
              >
                <td className="td-name" title={p.name}>{p.name}</td>
                <td className="td-cat">
                  <span className="cat-chip">{p.category}</span>
                </td>
                <td className="num td-price">${p.currentPrice.toFixed(2)}</td>
                <td className={`num td-change ${up ? 'pos' : 'neg'}`}>
                  {up ? '+' : ''}{p.priceChangePercent.toFixed(2)}%
                </td>
                <td className="num td-ma">${p.movingAverage.toFixed(2)}</td>
                <td>
                  <span className={`sig-badge ${sig.cls}`}>{sig.label}</span>
                </td>
                <td>
                  <button
                    className={`watch-btn ${isWatched ? 'watch-active' : ''}`}
                    onClick={e => { e.stopPropagation(); onToggleWatch(p.id); }}
                    title={isWatched ? 'Remove from watchlist' : 'Add to watchlist'}
                  >
                    {isWatched ? '★' : '☆'}
                  </button>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
