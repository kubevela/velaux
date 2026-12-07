// latestByKey hands on the result of only the newest promise started for each key, so a slow
// response to an earlier request never overwrites the answer to a later one.
export function latestByKey<T>() {
  const newest: Record<string, number> = {};
  let seq = 0;
  return (key: string, result: Promise<T>, deliver: (value: T) => void): Promise<void> => {
    const mine = ++seq;
    newest[key] = mine;
    return result.then((value) => {
      if (newest[key] === mine) {
        deliver(value);
      }
    });
  };
}
