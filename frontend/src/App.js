import React, { useState } from 'react';
import { usePriceFeed } from './hooks/usePriceFeed';
import { useWatchlist } from './hooks/useWatchlist';
import { useUserId } from './hooks/useUserId';
import { ProductTable } from './components/ProductTable';
import { SignalLog } from './components/SignalLog';
import { PriceChart } from './components/PriceChart';
import { WatchlistPanel } from './components/WatchlistPanel';
import './App.css';

export default function App() {
  const userId = useUserId();
  const { products, signals, connected } = usePriceFeed();
  const { watchlistIds, toggle } = useWatchlist(userId);
  const [selectedProduct, setSelectedProduct] = useState(null);
  const [activeTab, setActiveTab] = useState('feed'); // 'feed' | 'watchlist'

  const watchlistProducts = products.filter(p => watchlistIds.has(p.id));
  const buySignalCount = products.filter(p => p.signal === 'BUY').length;

  return (
    <div className="app">
      {/* ── Header ── */}
      <header className="header">
        <div className="header-left">
          <div className="logo">
            <span className="logo-mark">▲</span>
            <span className="logo-text">PriceStream</span>
          </div>
          <span className="header-sub">Real-time price movement tracker</span>
        </div>
        <div className="header-right">
          {buySignalCount > 0 && (
            <div className="buy-pill">
              <span className="buy-dot" />
              {buySignalCount} buy signal{buySignalCount !== 1 ? 's' : ''}
            </div>
          )}
          <div className={`conn-badge ${connected ? 'conn-live' : 'conn-off'}`}>
            <span className="conn-dot" />
            {connected ? 'Live' : 'Connecting…'}
          </div>
        </div>
      </header>

      {/* ── Body ── */}
      <div className="body">
        {/* ── Left: product feed + tabs ── */}
        <main className="main-panel">
          <div className="tab-bar">
            <button
              className={`tab-btn ${activeTab === 'feed' ? 'tab-active' : ''}`}
              onClick={() => setActiveTab('feed')}
            >
              All Products
              <span className="tab-count">{products.length}</span>
            </button>
            <button
              className={`tab-btn ${activeTab === 'watchlist' ? 'tab-active' : ''}`}
              onClick={() => setActiveTab('watchlist')}
            >
              Watchlist
              <span className="tab-count">{watchlistIds.size}</span>
            </button>
          </div>

          {activeTab === 'feed' ? (
            <ProductTable
              products={products}
              watchlistIds={watchlistIds}
              onToggleWatch={toggle}
              onSelect={setSelectedProduct}
              selected={selectedProduct}
            />
          ) : (
            <WatchlistPanel
              products={watchlistProducts}
              onToggleWatch={toggle}
              onSelect={setSelectedProduct}
              selected={selectedProduct}
            />
          )}
        </main>

        {/* ── Right: chart + signal log ── */}
        <aside className="side-panel">
          <PriceChart product={selectedProduct} />
          <SignalLog signals={signals} products={products} onSelect={setSelectedProduct} />
        </aside>
      </div>
    </div>
  );
}
