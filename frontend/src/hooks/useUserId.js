import { useState } from 'react';
import { v4 as uuidv4 } from 'uuid';

const KEY = 'pricestream_user_id';

export function useUserId() {
  const [userId] = useState(() => {
    let id = localStorage.getItem(KEY);
    if (!id) {
      id = `user-${uuidv4().slice(0, 8)}`;
      localStorage.setItem(KEY, id);
    }
    return id;
  });
  return userId;
}
