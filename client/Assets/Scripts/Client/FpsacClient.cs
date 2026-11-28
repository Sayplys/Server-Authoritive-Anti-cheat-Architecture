// Cliente Unity instrumentado (Fase 5 do plano; METODOLOGIA.md, 3.3.4 e 3.5.5).
//
// Camada fina sobre Fpsac.Client.NetClient (C# puro, testado fora do Unity):
// carrega o mapa e cria as caixas, põe a câmera na pose prevista, desenha as
// entidades remotas interpoladas e some com elas na remoção, lê a entrada pelo
// Input System (modo ao vivo) e registra a latência input-to-display.
//
// Argumentos de linha de comando (player) ou campos do Inspector (Editor):
//   -fpsac-server 127.0.0.1:7777   endereço do servidor
//   -fpsac-map <maps/arena.json>   mapa (o hash tem de bater com o do servidor)
//   -fpsac-trace <arquivo.trace>   modo replay: reproduz o agente -fpsac-agent do traço
//   -fpsac-agent 0                 agente do traço (= id; os agentes Go usam -external 0)
//   -fpsac-log <pasta>             unity.log.bin (formato dos agentes) e unity_latency.csv
//   -fpsac-fps 144                 taxa de quadros fixa (vSync desligado), registrada no log
//   -fpsac-quit                    replay: fecha o programa ~1 s depois do fim do traço
//   -fpsac-off                     não cria o cliente
using System;
using System.Collections;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Threading.Tasks;
using Fpsac.Client;
using Fpsac.Shared;
using UnityEngine;
using UnityEngine.InputSystem;

public sealed class FpsacClient : MonoBehaviour
{
    [Header("Conexão (sobrescritos por argumentos -fpsac-*)")]
    public string server = "127.0.0.1:7777";
    [Tooltip("Relativo à raiz do repositório no Editor")] public string mapPath = "maps/arena.json";
    [Tooltip("Vazio = modo ao vivo")] public string tracePath = "";
    public int traceAgent = 0;
    [Tooltip("Vazio = sem log")] public string logDir = "runs/unity";
    public int targetFps = 144;

    [Header("Ao vivo")]
    public float mouseSensitivity = 0.1f;

    NetClient net;
    Task joinTask;
    string status = "carregando";
    Camera cam;
    readonly List<RemoteEntity> remote = new List<RemoteEntity>();
    readonly Dictionary<int, GameObject> avatars = new Dictionary<int, GameObject>();
    float yaw, pitch;
    bool replay;
    bool quitAtEnd;
    float finishedAt = -1;

    // Latência input-to-display: carimbos no relógio do Unity.
    StreamWriter latency;
    uint lastDisplayedSeq;
    double clockOffset; // realtimeSinceStartupAsDouble − NowNs/1e9 do NetClient

    [RuntimeInitializeOnLoadMethod(RuntimeInitializeLoadType.AfterSceneLoad)]
    static void Bootstrap()
    {
        if (Arg("-fpsac-off") != null || FindAnyObjectByType<FpsacClient>() != null) return;
        new GameObject("FPSAC").AddComponent<FpsacClient>();
    }

    static string Arg(string name)
    {
        var a = Environment.GetCommandLineArgs();
        for (int i = 0; i < a.Length; i++)
            if (a[i] == name) return i + 1 < a.Length && !a[i + 1].StartsWith("-fpsac-") ? a[i + 1] : "";
        return null;
    }

    static string RepoPath(string p)
    {
        if (string.IsNullOrEmpty(p) || Path.IsPathRooted(p)) return p;
        // No Editor, Application.dataPath = <repo>/client/Assets.
        return Path.GetFullPath(Path.Combine(Application.dataPath, "..", "..", p));
    }

    void Start()
    {
        server = Arg("-fpsac-server") ?? server;
        mapPath = RepoPath(Arg("-fpsac-map") ?? mapPath);
        tracePath = RepoPath(Arg("-fpsac-trace") ?? tracePath);
        if (int.TryParse(Arg("-fpsac-agent"), out int ag)) traceAgent = ag;
        logDir = RepoPath(Arg("-fpsac-log") ?? logDir);
        if (int.TryParse(Arg("-fpsac-fps"), out int fps)) targetFps = fps;
        quitAtEnd = Arg("-fpsac-quit") != null;

        QualitySettings.vSyncCount = 0;
        Application.targetFrameRate = targetFps;
        Application.runInBackground = true;

        try
        {
            var map = MapData.Parse(File.ReadAllBytes(mapPath));
            BuildMap(map);
            replay = !string.IsNullOrEmpty(tracePath);
            var cfg = new ClientConfig
            {
                Server = server,
                Map = map,
                Trace = replay ? new TraceFile(File.ReadAllBytes(tracePath)) : null,
                TraceAgent = traceAgent,
                LogDir = string.IsNullOrEmpty(logDir) ? null : logDir,
                Nonce = 0xC11E0000u | (uint)traceAgent,
            };
            net = new NetClient(cfg);
            clockOffset = Time.realtimeSinceStartupAsDouble - net.NowNs / 1e9;
            if (cfg.LogDir != null) OpenLatencyLog(cfg.LogDir);
            status = $"entrando em {server}";
            joinTask = Task.Run(() => net.Join());
        }
        catch (Exception e)
        {
            status = "erro: " + e.Message;
            Debug.LogException(e);
        }
        cam = Camera.main != null ? Camera.main : new GameObject("Camera").AddComponent<Camera>();
        cam.nearClipPlane = 0.05f;
        StartCoroutine(EndOfFrame());
    }

    void OpenLatencyLog(string dir)
    {
        Directory.CreateDirectory(dir);
        latency = new StreamWriter(Path.Combine(dir, "unity_latency.csv"));
        latency.WriteLine($"# modo={(replay ? "replay" : "ao_vivo")} target_fps={targetFps} vsync=0 unity={Application.unityVersion}");
        latency.WriteLine("seq,t_input_s,t_display_s,latency_ms,frame");
    }

    void BuildMap(MapData map)
    {
        var root = new GameObject("Mapa").transform;
        var floor = GameObject.CreatePrimitive(PrimitiveType.Plane);
        floor.transform.SetParent(root);
        floor.transform.localScale = new Vector3(8, 1, 8);
        Destroy(floor.GetComponent<Collider>());
        foreach (var b in map.Boxes)
        {
            var go = GameObject.CreatePrimitive(PrimitiveType.Cube);
            go.name = b.Name;
            go.transform.SetParent(root);
            go.transform.position = new Vector3((float)(b.Min[0] + b.Max[0]) / 2, (float)(b.Min[1] + b.Max[1]) / 2, (float)(b.Min[2] + b.Max[2]) / 2);
            go.transform.localScale = new Vector3((float)(b.Max[0] - b.Min[0]), (float)(b.Max[1] - b.Min[1]), (float)(b.Max[2] - b.Min[2]));
            Destroy(go.GetComponent<Collider>());
            go.GetComponent<Renderer>().material.color = TagColor(b.Tag);
        }
    }

    static Color TagColor(string tag)
    {
        switch (tag)
        {
            case "wall": return new Color(0.36f, 0.38f, 0.44f);
            case "cover": return new Color(0.75f, 0.54f, 0.24f);
            case "platform": return new Color(0.25f, 0.49f, 0.75f);
            case "block": return new Color(0.5f, 0.66f, 0.82f);
            case "walkway": return new Color(0.61f, 0.42f, 0.77f);
        }
        return Color.gray;
    }

    void Update()
    {
        if (net == null) return;
        if (joinTask != null && joinTask.IsCompleted)
        {
            if (joinTask.IsFaulted) status = "erro: " + joinTask.Exception?.GetBaseException().Message;
            else status = net.Started ? "em jogo" : $"id {net.PlayerId}; esperando o início";
        }
        if (!replay) SampleInput();
        if (replay && net.Finished)
        {
            if (finishedAt < 0) { finishedAt = Time.realtimeSinceStartup; status = "traço concluído"; }
            else if (Time.realtimeSinceStartup - finishedAt > 1f)
            {
                latency?.Flush();
                if (quitAtEnd) { quitAtEnd = false; Application.Quit(); }
            }
        }
    }

    void SampleInput()
    {
        var kb = Keyboard.current;
        var mouse = Mouse.current;
        if (kb == null || mouse == null) return;
        var d = mouse.delta.ReadValue();
        yaw = (float)Sim.WrapYaw(yaw + d.x * mouseSensitivity);
        pitch = Mathf.Clamp(pitch + d.y * mouseSensitivity, -89f, 89f);
        float mx = (kb.dKey.isPressed ? 1 : 0) - (kb.aKey.isPressed ? 1 : 0);
        float mz = (kb.wKey.isPressed ? 1 : 0) - (kb.sKey.isPressed ? 1 : 0);
        byte buttons = 0;
        if (kb.spaceKey.isPressed) buttons |= Proto.ButtonJump;
        if (mouse.leftButton.isPressed) buttons |= Proto.ButtonFire;
        net.SetLiveInput(new InputSample { MX = mx, MZ = mz, Yaw = yaw, Pitch = pitch, Buttons = buttons, SampledAt = Time.realtimeSinceStartupAsDouble });
    }

    uint frameMaxSeq;

    void LateUpdate()
    {
        if (net == null || !net.Started) return;
        var p = net.Predict(out frameMaxSeq);
        cam.transform.SetPositionAndRotation(
            new Vector3((float)p.Pos.X, (float)(p.Pos.Y + net.Pp.EyeH), (float)p.Pos.Z),
            Quaternion.Euler(-(float)p.Pitch, (float)p.Yaw, 0)); // yaw 0 = +Z, 90 = +X, como no Unity

        net.Remote(remote);
        var seen = new HashSet<int>();
        foreach (var e in remote)
        {
            seen.Add(e.Id);
            if (!avatars.TryGetValue(e.Id, out var go))
            {
                go = GameObject.CreatePrimitive(PrimitiveType.Capsule);
                go.name = "Jogador " + e.Id;
                Destroy(go.GetComponent<Collider>());
                go.GetComponent<Renderer>().material.color = e.Team == 0 ? new Color(0.82f, 0.28f, 0.23f) : new Color(0.18f, 0.62f, 0.34f);
                avatars[e.Id] = go;
            }
            // Remoção por evento: sem estado espacial, a entidade some na hora.
            go.SetActive(e.Visible);
            if (e.Visible)
                go.transform.SetPositionAndRotation(
                    new Vector3((float)e.Pos.X, (float)e.Pos.Y + 0.9f, (float)e.Pos.Z),
                    Quaternion.Euler(0, (float)e.Yaw, 0));
        }
        foreach (var kv in avatars) if (!seen.Contains(kv.Key)) kv.Value.SetActive(false);
    }

    /// <summary>Depois que o quadro é desenhado: registra, para cada comando
    /// cujo efeito previsto apareceu pela primeira vez neste quadro, o instante
    /// da entrada e o da exibição, ambos com Time.realtimeSinceStartupAsDouble.</summary>
    IEnumerator EndOfFrame()
    {
        var wait = new WaitForEndOfFrame();
        while (true)
        {
            yield return wait;
            if (latency == null || net == null || !net.Started) continue;
            double shown = Time.realtimeSinceStartupAsDouble;
            for (uint s = lastDisplayedSeq + 1; s <= frameMaxSeq; s++)
            {
                double tin = net.InputTimeOf(s);
                if (double.IsNaN(tin)) tin = net.SentAtNs(s) / 1e9 + clockOffset; // replay: entrada = envio
                latency.WriteLine(string.Format(CultureInfo.InvariantCulture, "{0},{1:F6},{2:F6},{3:F3},{4}",
                    s, tin, shown, (shown - tin) * 1000, Time.frameCount));
            }
            if (frameMaxSeq > lastDisplayedSeq) lastDisplayedSeq = frameMaxSeq;
            if (Time.frameCount % 64 == 0) latency.Flush(); // o CSV sobrevive a um encerramento abrupto
        }
    }

    void OnGUI()
    {
        GUI.Label(new Rect(10, 10, 900, 22), $"FPSAC · {status} · {(replay ? "replay do agente " + traceAgent : "ao vivo (WASD, mouse, espaço)")} · {1f / Mathf.Max(Time.smoothDeltaTime, 1e-4f):F0} fps");
    }

    void OnApplicationQuit() => OnDestroy();

    void OnDestroy()
    {
        net?.Dispose();
        net = null;
        latency?.Dispose();
        latency = null;
    }
}
