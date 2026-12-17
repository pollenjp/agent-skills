{
  description = "pjp-diagram-diff-anim skill の依存 (PlantUML / graphviz / SVG ラスタライズ / GIF)";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
  };

  # skill は symlink 経由で読まれるが、実体はこの作業クローン。実体の skill のディレクトリを
  # path: で読む (`nix develop "path:<skill dir>"`。素のパスで読むと、skill を置いた git の repo 全体を
  # /nix/store へ写す)。**flake.lock は必ず commit する**
  # (lock が無いと nix がその場で書こうとして、環境によっては落ちる)。
  outputs =
    { nixpkgs, ... }:
    let
      inherit (nixpkgs) lib;

      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      forAllSystems = lib.genAttrs systems;

      # PlantUML は Java (AWT) で、rsvg-convert は自前で文字を組む。どちらも
      # フォントが無ければ豆腐 (□□□) になるので store のフォントを足す。
      #
      # PlantUML 側は **-static でなければならない**。可変フォント
      # (NotoSansCJK-VF.otf.ttc) を OpenJDK は描画できず、エラーも警告も
      # 出さないまま豆腐になる。
      fontsConfFor =
        pkgs:
        pkgs.makeFontsConf {
          fontDirectories = [
            pkgs.noto-fonts-cjk-sans-static
            pkgs.dejavu_fonts
          ];
        };

      packagesFor =
        pkgs:
        let
          fontsConf = fontsConfFor pkgs;
        in
        rec {
          default = plantuml;

          # nixpkgs の plantuml は JDK と graphviz を抱えて GRAPHVIZ_DOT まで
          # 設定済みなので、足すのはフォントだけでよい。
          plantuml = pkgs.symlinkJoin {
            name = "plantuml-with-fonts-${pkgs.plantuml.version}";
            paths = [ pkgs.plantuml ];
            nativeBuildInputs = [ pkgs.makeWrapper ];
            postBuild = ''
              wrapProgram "$out/bin/plantuml" --set FONTCONFIG_FILE ${fontsConf}
            '';
            meta = pkgs.plantuml.meta // {
              mainProgram = "plantuml";
            };
          };
        };
    in
    {
      packages = forAllSystems (system: packagesFor nixpkgs.legacyPackages.${system});

      # scripts/anim-one.sh は、PATH に道具が無ければここへ入り直す。
      devShells = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          tools = packagesFor pkgs;
        in
        {
          default = pkgs.mkShellNoCC {
            packages = [
              tools.plantuml
              pkgs.graphviz # dot -Tjson でレイアウト座標を取る
              pkgs.nodejs_24 # パイプライン本体 (npm パッケージは使わない)
              pkgs.librsvg # rsvg-convert: SVG -> PNG
              pkgs.ffmpeg # PNG 列 -> GIF、比較画像の並べ
            ];
            # rsvg-convert / ffmpeg は wrap していないので shell 全体へ渡す
            shellHook = ''
              export FONTCONFIG_FILE=${fontsConfFor pkgs}
            '';
          };
        }
      );

      formatter = forAllSystems (system: nixpkgs.legacyPackages.${system}.nixfmt);
    };
}
