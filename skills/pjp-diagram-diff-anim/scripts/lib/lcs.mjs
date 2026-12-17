// 最長共通部分列。順序に意味がある並びの突合に使う。
//
// シーケンス図のメッセージも、アクティビティ図のステップも「集合」ではなく
// 「並び」なので、id での突合ができない。1 つ挿入すると以降が全部ずれるため。
// テキストの diff と同じ考え方で対応づける。

/**
 * 2 つの並びの最長共通部分列。返すのは対応が付いた添字の組。
 * 対象はせいぜい数十件なので素朴な DP でよい。
 */
export function lcsPairs(a, b, keyOf = (x) => x) {
  const n = a.length;
  const m = b.length;
  const dp = Array.from({ length: n + 1 }, () => new Array(m + 1).fill(0));
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      dp[i][j] =
        keyOf(a[i]) === keyOf(b[j])
          ? dp[i + 1][j + 1] + 1
          : Math.max(dp[i + 1][j], dp[i][j + 1]);
    }
  }
  const pairs = [];
  let i = 0;
  let j = 0;
  while (i < n && j < m) {
    if (keyOf(a[i]) === keyOf(b[j])) {
      pairs.push([i, j]);
      i++;
      j++;
    } else if (dp[i + 1][j] >= dp[i][j + 1]) {
      i++;
    } else {
      j++;
    }
  }
  return pairs;
}

/**
 * LCS の対応から、前後で一致する id を振る。
 * @returns { beforeIds, afterIds }
 */
export function alignedIds(a, b, keyOf, prefix) {
  const pairs = lcsPairs(a, b, keyOf);
  const beforeIds = new Array(a.length).fill(null);
  const afterIds = new Array(b.length).fill(null);
  pairs.forEach(([i, j], k) => {
    beforeIds[i] = `${prefix}:${k}`;
    afterIds[j] = `${prefix}:${k}`;
  });
  beforeIds.forEach((v, i) => {
    if (!v) beforeIds[i] = `${prefix}:before-only:${i}`;
  });
  afterIds.forEach((v, j) => {
    if (!v) afterIds[j] = `${prefix}:after-only:${j}`;
  });
  return { beforeIds, afterIds };
}
