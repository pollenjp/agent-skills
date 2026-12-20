# agent-skills の道具の flake。flake.nix と flake.lock だけのディレクトリ (repo の nix/) に置き、path: で読む。
#
# git の repo の中の flake を素のパス (nix develop・nix develop "${repo_root}") で読むと、nix によっては repo 全体
# (commit していない変更も) を /nix/store へ写し、作業ツリーが変わるたびに写しが増える。path: で読むと写るのは
# このディレクトリだけで、中身が同じなら写しは増えない (skill pjp-dep-tools の「flake を置く場所」)。
# path: は git を見ずにディレクトリの中身を全部写すので、ここには flake.nix と flake.lock のほかを置かない。
#
# flake.lock は素の nix flake update で上げない (公開から 7 日以上たった nixpkgs に限る。AGENTS.md の「依存の版を上げる」)。
{
  description = "pollenjp/agent-skills の lint・render・試験の道具";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
  };

  outputs =
    { nixpkgs, ... }:
    let
      inherit (nixpkgs) lib;

      # x86_64-darwin (Intel Mac) は nixpkgs 26.11 でサポートが打ち切られているので含めない
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      forAllSystems = lib.genAttrs systems;
    in
    {
      # scripts/*.sh が使う道具。どの script も、道具が PATH に無いとこの devShell へ path: で自動で入り直すので、
      # 普段は nix develop を意識しなくてよい。
      #
      #   ./scripts/lint.sh          そのまま動く (要れば devShell へ入る)
      #   nix develop path:./nix     手で入るとき (repo の root で)
      devShells = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          default = pkgs.mkShellNoCC {
            packages = [
              pkgs.shfmt # mvdan/sh
              pkgs.shellcheck
              pkgs.nixfmt # *.nix の整形の確かめ
              pkgs.yq-go # mikefarah/yq。frontmatter を YAML として読む (dotfiles の check-claude-frontmatter.sh も)
              pkgs.jq # plugin.json・marketplace.json を読む
              pkgs.git # dotfiles の決まった commit を取り出す・dist branch に積む
              pkgs.python3 # repo の python の script と試験 (標準ライブラリだけで書き、3.8 以降で動く形)
              pkgs.mise # mise.toml (mise.lock) に固定した Go と静的解析ツールを入れる・起こす
            ];
          };
        }
      );

      formatter = forAllSystems (system: nixpkgs.legacyPackages.${system}.nixfmt);
    };
}
