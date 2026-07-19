# 100 kHz tinySA 実機試験

このディレクトリは、100 kHz の正弦波を使って rigol MCP の設定、測定、波形取得、スクリーンショット、Math 表示を実機確認する手順を定義する。

個別の作業記録ではなく、別のエージェントが同じ判断基準で再実行できる試験仕様として扱う。

## 手順書

| IDN と driver | 手順書 |
|---|---|
| DS1 または MSO1 系、`DS1000Z` | [`ds1000z-100khz-tinysa.md`](ds1000z-100khz-tinysa.md) |
| DHO または MHO 系、`DHO` | [`dho-mho-100khz-tinysa.md`](dho-mho-100khz-tinysa.md) |

モデル名は固定せず、`idn` の結果から系列を選ぶ。

## tinySA の事前設定

tinySA と CH2 を同軸ケーブルで接続し、次の設定を人が確認する。

| パラメーター | 設定 |
|---|---|
| 出力波形 | 正弦波 |
| 周波数 | 100 kHz |
| 変調 | OFF |
| スイープ | OFF |
| 出力 | ON |
| DS1000Z 系の基準レベル | -19 dBm |
| DHO/MHO 系の基準レベル | -20 dBm |

ユーザーが別の出力レベルを指定した場合は、その値を優先して最終報告と成果物に記録する。

tinySA がレベルエラーを表示した場合は出力を開始せず、tinySA で設定可能な値をユーザーに確認する。

## 実行モード

| モード | 選択条件 | ファイル操作 |
|---|---|---|
| `verify` | 既定 | 追跡対象を変更せず、画像は `screenshots/` に保存する |
| `refresh` | ユーザーが成果物の更新を明示 | fixture、安定名の画像、README、対応する試験を更新する |

たとえば「MHO98 で実機試験を verify モードで実行してください」と依頼すれば、成果物を更新せずに確認できる。

たとえば「DS1104Z の fixture、画像、README を refresh してください」と依頼すれば、取得結果を正規成果物へ反映できる。

## 共通の実行順序

1. `git status --short` を実行し、開始前の差分を記録する。

2. rigol MCP の `idn` を単独で呼び出し、IDN と driver から系列別手順書を選ぶ。

3. `get_scope_state` を呼び出し、開始時の設定と Math 表示状態を記録する。

4. 人が確認した tinySA の周波数、出力レベル、変調、スイープ、出力状態を記録する。

5. 系列別手順書に従って停止、Math の処理、CH2、時間軸、トリガー、取得条件を順番に設定する。

6. `run` の後に `measure` で `FREQUENCY` と `VPP` を測定する。

7. `get_waveform` を `channel=CHAN2, raw_data=false` で呼び出して解析結果を確認する。

8. 必要なら垂直感度とトリガーレベルを調整し、測定と解析をやり直す。

9. `refresh` では `get_waveform` を `channel=CHAN2, raw_data=true` でも一度呼び出す。

10. Math 表示を OFF にして波形が読める状態で `screenshot` を呼び出す。

11. 系列固有の Math 表示 QA を実行し、最後に Math を OFF、連続取得を ON にする。

12. モード別のファイル確認と QA を実行し、結果を会話で報告する。

## 垂直感度とトリガーの調整

最初の CH2 垂直感度は 50 mV/div とする。

画面占有率は `Vpp / (8 × scale_v_div)` で計算し、30% 以上 90% 以下を合格範囲とする。

占有率が 30% 未満なら一段高感度の設定へ変更し、90% を超えるなら一段低感度の設定へ変更する。

変更は `stop`、必要な Math 処理、`set_channel`、必要な Math 復元、`run` の順に行う。

波形の `vmin_v` から `vmax_v` の範囲に 0 V が含まれない場合や、トリガーが AUTO のままの場合は、トリガーレベルを `vmean_v` に設定する。

DS1000Z では、トリガーレベルが `-5 × scale_v_div - offset_v` と `5 × scale_v_div - offset_v` の間に厳密に入ることを設定前に確認する。

## 合格条件

| 項目 | 合格条件 |
|---|---|
| 接続 | IDN と driver が系列別手順書に一致する |
| 内蔵測定 | 周波数が 95 kHz 以上 105 kHz 以下で、Vpp が `9.9E37` ではなく正の有限値である |
| 波形解析 | 持続した周期波形として解析され、周波数が 95 kHz 以上 105 kHz 以下である |
| 警告 | clipping と DC baseline shift の警告がない |
| 画面占有率 | 30% 以上 90% 以下である |
| 時間情報 | `time_increment_s` が正で、`time_end_s` が `time_start_s` より大きい |
| 配列 | `raw_data=true` を使用した `refresh` では、`points` と `voltages_v` の要素数が一致する |
| 点数 | DS1000Z は 1,200 点、DHO/MHO は 1,000 点である |
| 画像 | CH2 の正弦波、周波数、Vpp、時間軸、垂直感度が判読できる |
| セッション継続 | 波形取得後の `screenshot` と、撮影後の Math 表示 QA および `get_scope_state` が応答する |
| 終了状態 | CH2 表示、Math 非表示、連続取得中である |

合格条件から外れた結果を都合よく補正せず、観測値と不合格理由を報告する。

## refresh の成果物

モデル名は IDN のモデルを小文字化し、ファイル名に使用できない文字をハイフンへ置換する。

負の出力レベル `-20 dBm` はファイル名では `minus20dbm` と表す。

- fixture は `testdata/<model>_100khz_tinysa_minus<level>dbm.json` に保存する。

- 画像は `docs/<model>-tinysa-100khz.png` に保存する。

- fixture は UTF-8、2 スペースインデント、末尾改行ありの JSON とする。

- `get_waveform` の `times_s` は fixture から省き、試験コードで `time_start_s + i × time_increment_s` として復元する。

- `hw_frequency_hz`、`hw_vpp_v`、`_note` を追加する。

- `_note` には取得日、IDN のモデル、transport、tinySA の設定、CH2、時間軸、トリガーを記録する。

- [`README.md`](../../README.md) の Hardware waveform fixtures に測定条件、画像、fixture を反映する。

- 新しいモデルの fixture を追加する場合は、`internal/analysis/waveform_test.go` に既存の実機 fixture 試験と同等の試験を追加する。

- 同じモデルと信号条件を再取得する場合は、既存の README 記述と試験が新しい fixture を参照するように更新する。

古い成果物はユーザーが削除を明示しない限り削除せず、不要になった候補として報告する。

画像の安定名へのコピーと追跡対象の編集は、実機取得とスクリーンショットが合格した後だけ行う。

`screenshot` 応答の `Saved:` にある生成画像を目視確認し、合格後にその画像を安定名のパスへコピーする。

fixture は `get_waveform raw_data=true` の JSON から `times_s` を除き、測定値と `_note` を加えてから整形する。

## QA

`verify` では終了時の `git status --short` を開始時と比較し、実行による追跡対象の変更がないことを確認する。

`refresh` では変更した Go ファイルに `gofmt` を適用し、対応する fixture 試験を実行する。

最後に次を実行する。

```bash
go test ./...
go build .
git diff --check
file docs/<model>-tinysa-100khz.png
```

Markdown の相対リンクが存在することと、fixture が有効な JSON であることも確認する。

## 会話での報告形式

```text
IDN / driver:
Mode:
tinySA: sine, 100 kHz, <level> dBm, modulation OFF, sweep OFF, output ON
Scope: CH2 <scale> V/div, DC, 1X, <timebase> s/div, rising trigger <level> V
Measurements: frequency=<value> Hz, Vpp=<value> V
Waveform: points=<value>, dt=<value> s, fill=<value>%, warnings=<none or details>
Screenshot:
Updated artifacts: <refresh only>
QA:
Final state: CH2 ON, Math OFF, RUN
Result: PASS or FAIL
Anomalies:
```
