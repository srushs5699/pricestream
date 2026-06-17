import React, { useEffect, useState } from 'react';
import { LineChart, Line, XAxis, YAxis, Tooltip, ResponsiveContainer, ReferenceLine } from 'recharts';
import { usePriceHistory } from '../hooks/usePriceHistory';
import { subscribe, PRICE_SUBSCRIPTION } from '../lib/gql';

function fmtTime(iso) {
  try {
    return new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' });
  } catch { return iso; }
}

export function PriceChart({ product }) {
  const history = usePriceHistory(product?.id);
  const [livePoints, setLivePoints] = useState([]);

  // Reset live points when product changes
  useEffect(() => setLivePoints([]), [product?.id]);

  // Append live updates for the selected product
  useEffect(() => {
    if (!product?.id) return;
    const unsub = subscribe(
      PRICE_SUBSCRIPTION, {},
      (data) => {
        const p = data?.priceUpdated;
        if (p?.id !== product.id) return;
        setLivePoints(prev => [...prev, { timestamp: p.lastUpdated, price: p.currentPrice }].slice(-60));
      },
      console.error
    );
    return () => unsub();
  }, [product?.id]);

  if (!product) {
    return (
      <div className="chart-empty">
        <div className="chart-empty-icon">📈</div>
        <div className="chart-empty-text">Select a product to see its price chart</div>
      </div>
    );
  }

  // Merge seeded history + live points, deduplicate, last 60
  const combined = [...history, ...livePoints]
    .filter((v, i, arr) => arr.findIndex(x => x.timestamp === v.timestamp) === i)
    .slice(-60)
    .map(pt => ({ ...pt, price: Number(pt.price.toFixed(2)) }));

  const prices = combined.map(p => p.price);
  const minP = prices.length ? Math.min(...prices) * 0.995 : 0;
  const maxP = prices.length ? Math.max(...prices) * 1.005 : 100;
  const ma = product.movingAverage;

  const sigColor = product.signal === 'BUY' ? '#22c55e' : product.signal === 'WATCH' ? '#f59e0b' : '#6366f1';

  return (
    <div className="chart-panel">
      <div className="chart-header">
        <div>
          <div className="chart-title" title={product.name}>{product.name}</div>
          <div className="chart-meta">{product.category}</div>
        </div>
        <div className="chart-price-block">
          <span className="chart-current">${product.currentPrice.toFixed(2)}</span>
          <span className={`chart-pct ${product.priceChange >= 0 ? 'pos' : 'neg'}`}>
            {product.priceChange >= 0 ? '+' : ''}{product.priceChangePercent.toFixed(2)}%
          </span>
        </div>
      </div>

      <ResponsiveContainer width="100%" height={180}>
        <LineChart data={combined} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
          <XAxis
            dataKey="timestamp"
            tickFormatter={fmtTime}
            tick={{ fontSize: 10, fill: '#94a3b8' }}
            interval="preserveStartEnd"
            minTickGap={40}
          />
          <YAxis
            domain={[minP, maxP]}
            tick={{ fontSize: 10, fill: '#94a3b8' }}
            tickFormatter={v => `$${v.toFixed(0)}`}
            width={52}
          />
          <Tooltip
            formatter={(v) => [`$${Number(v).toFixed(2)}`, 'Price']}
            labelFormatter={fmtTime}
            contentStyle={{ background: '#1e293b', border: '1px solid #334155', borderRadius: 6, fontSize: 12 }}
            labelStyle={{ color: '#94a3b8' }}
            itemStyle={{ color: '#e2e8f0' }}
          />
          {ma && (
            <ReferenceLine
              y={ma}
              stroke="#f59e0b"
              strokeDasharray="4 4"
              strokeWidth={1}
              label={{ value: `MA $${ma.toFixed(2)}`, position: 'right', fontSize: 10, fill: '#f59e0b' }}
            />
          )}
          <Line
            type="monotone"
            dataKey="price"
            stroke={sigColor}
            strokeWidth={2}
            dot={false}
            isAnimationActive={false}
          />
        </LineChart>
      </ResponsiveContainer>

      <div className="chart-footer">
        <span className="chart-ma-label">30d MA: <strong>${ma.toFixed(2)}</strong></span>
        <span className={`chart-signal sig-badge sig-${product.signal.toLowerCase()}`}>
          {product.signal === 'BUY' ? '🟢' : product.signal === 'WATCH' ? '🟡' : '⚪'} {product.signal}
        </span>
      </div>
    </div>
  );
}
