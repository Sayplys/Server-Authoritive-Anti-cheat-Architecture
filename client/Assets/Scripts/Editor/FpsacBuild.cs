// Menu FPSAC > Build Linux Player: gera o player usado nos ensaios (replay de
// traço e varredura de memória), em client/Builds/fpsac-client/.
using UnityEditor;
using UnityEditor.Build.Reporting;
using UnityEngine;

public static class FpsacBuild
{
    /// <summary>Põe o cliente na cena aberta, para configurar os campos no
    /// Inspector antes do Play (sem ele, o objeto só é criado no Play, com os
    /// valores padrão do modo ao vivo).</summary>
    [MenuItem("FPSAC/Adicionar cliente à cena")]
    public static void AddClient()
    {
        var c = Object.FindAnyObjectByType<FpsacClient>();
        if (c == null)
        {
            var go = new GameObject("FPSAC");
            c = go.AddComponent<FpsacClient>();
            UnityEditor.Undo.RegisterCreatedObjectUndo(go, "Adicionar cliente FPSAC");
            UnityEditor.SceneManagement.EditorSceneManager.MarkSceneDirty(go.scene);
        }
        Selection.activeGameObject = c.gameObject;
    }

    [MenuItem("FPSAC/Build Linux Player")]
    public static void BuildLinux()
    {
        var scenes = new[] { "Assets/Scenes/SampleScene.unity" };
        var opts = new BuildPlayerOptions
        {
            scenes = scenes,
            locationPathName = "Builds/fpsac-client/fpsac-client.x86_64",
            target = BuildTarget.StandaloneLinux64,
            options = BuildOptions.None,
        };
        BuildReport r = BuildPipeline.BuildPlayer(opts);
        Debug.Log($"FPSAC: build {r.summary.result}, {r.summary.totalSize / 1e6:F1} MB em {r.summary.outputPath}");
    }
}
