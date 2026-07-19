# DHO/MHO 系 100 kHz tinySA 試験

この手順は、`idn` の driver が `DHO` で、IDN のモデルが DHO または MHO 系の場合に使用する。

共通規則と合格条件は [`README.md`](README.md) に従う。

## 基準実績

| 項目 | MHO98 の実績値 |
|---|---|
| tinySA | tinySA、100 kHz、-20 dBm |
| CH2 | DC、1X、10 mV/div、offset 0 V |
| 時間軸 | 5 µs/div、offset 0 s |
| トリガー | CH2、立ち上がり、0 V |
| 測定 | 100.03 kHz、64.293 mVpp |
| 波形 | 1,000 点、50 ns/point |

実績値は合否判定の固定値ではなく、初期設定と異常検知の参考値として使用する。

## 実行手順

1. `idn` の IDN、driver、transport を記録する。

2. `get_scope_state` を呼び出し、CH2、時間軸、トリガー、取得、Math1 の開始状態を記録する。

3. `stop` を呼び出す。

4. Math1 が表示されていた場合は、`set_math` を `display=false` で呼び出す。

DHO/MHO の Math 操作は内部で `:MATH1:` 経路を使用し、表示変更後にも完全な Math 状態が返ることを確認する。

5. `set_channel` を次の引数で呼び出す。

```json
{"channel":"CHAN2","display":true,"coupling":"DC","probe":1,"scale_v_div":0.05,"offset_v":0}
```

6. `set_timebase` を次の引数で呼び出す。

```json
{"scale_s_div":0.000005,"offset_s":0}
```

7. `set_trigger` を次の引数で呼び出す。

```json
{"source":"CHAN2","slope":"POS","level":0}
```

8. `set_acquire` を次の引数で呼び出す。

```json
{"type":"NORMAL","memory_depth":"AUTO"}
```

`bits` は HRES 専用なので、この NORMAL 取得では指定しない。

9. 開始時に Math1 が表示されていた場合は、`set_math` を `display=true` で呼び出して一度復元し、完全な Math 状態が返ることを確認する。

10. `run` を呼び出し、返されたトリガー状態を記録する。

11. 開始時に Math1 が表示されていた場合は、`stop`、`set_math display=false`、`run` の順に呼び出して時間波形表示へ戻す。

12. `measure` を `channel=CHAN2, item=FREQUENCY` で呼び出す。

13. `measure` を `channel=CHAN2, item=VPP` で呼び出す。

14. `get_waveform` を `channel=CHAN2, raw_data=false` で呼び出す。

15. `refresh` の場合、`get_waveform` を `channel=CHAN2, raw_data=true` で呼び出して fixture 用データを保持する。

DHO/MHO の `:WAV:DATA?` は ASCII CSV 経路であり、MCP の結果が 1,000 点の波形になることを確認する。

`get_waveform` 内部の停止と再開に任せ、呼び出し前後へ追加の `stop` や `run` を挟まない。

16. Vpp と波形の最小値、最大値、平均値から、共通手順の垂直感度とトリガー調整が必要か判定する。

MHO98 の基準実績では 50 mV/div の画面占有率が約 16% なので、10 mV/div への変更が想定される。

設定を変更した場合は、`measure` 2 項目と `get_waveform raw_data=false` を再実行し、`refresh` の raw data は最終設定で取り直す。

17. Math1 が OFF で CH2 の正弦波が表示された状態で `screenshot` を呼び出す。

18. Math1 表示経路の QA のため、`stop`、`set_math display=true`、`set_math display=false`、`run` の順に一度ずつ呼び出す。

各 `set_math` の応答に要求した表示状態を含む完全な Math 状態が返ることを確認する。

19. `get_scope_state` を呼び出し、CH2 が表示中、Math1 が非表示、時間軸とトリガーが最終設定であることを確認する。

## 系列固有の合格条件

- driver が `DHO` である。

- raw waveform が ASCII CSV 経路から 1,000 点として返る。

- Math1 表示の ON と OFF が完全な状態を返し、その後の `run` と `get_scope_state` が応答する。

- スクリーンショットが PNG であり、CH2 の時間波形が判読できる。

## refresh の反映先

MHO98 を -20 dBm で再取得する場合の既定パスは次のとおりである。

- `testdata/mho98_100khz_tinysa_minus20dbm.json`

出力レベルやモデルが異なる場合は、共通手順の命名規則を適用する。
