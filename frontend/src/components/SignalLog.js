import React from 'react';

function fmtTime(iso) {
  try { return new Date(iso).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' }); }
  catch { return ''; }
}

export function SignalLog({ signals, onSelect, products }) {
  const productMap = Object.fromEntries((products || []).map(p => [p.id, p]));

  return (
    <div className="signal-log">
      <div className="signal-log-header">
        <span>Buy Signals</span>
        <span className="signal-count">{signals.length}</span>
      </div>

      {signals.length === 0 && (
        <div className="signal-empty">
          Watching for price drops ≥ 5% below 30-day moving average…
        </div>
      )}

      <div className="signal-list">
        {signals.map(sig => (
          <div
            key={sig.id}
            className="signal-item"
            onClick={() => {
              const p = productMap[sig.productId];
              if (p) onSelect(p);
            }}
          >
            <div className="sig-pulse" />
            <div className="signal-body">
              <div className="signal-name" title={sig.productName}>{sig.productName}</div>
              <div className="signal-detail">
                <span className="sig-price">${sig.triggerPrice.toFixed(2)}</span>
                <span className="sig-drop">↓ {sig.dropPercent.toFixed(1)}% below MA</span>
              </div>
            </div>
            <div className="signal-time">{fmtTime(sig.triggeredAt)}</div>
          </div>
        ))}
      </div>
    </div>
  );
}
