package main

import (
	"errors"
	"path/filepath"

	"gioui.org/app"
	"git.wow.st/gmp/jni"
	"github.com/guohuiyuan/go-music-dl/internal/web"
)

func configureAppUpdates(dir string) {
	web.ConfigureAndroidUpdate(dir, launchAPKInstaller)
}

func launchAPKInstaller(path string) error {
	return jni.Do(jni.JVMFor(app.JavaVM()), func(env jni.Env) error {
		ctx := jni.Object(app.AppContext())
		provider, err := loadMusicDLJavaClass(env, ctx, "org.gioui.MusicDLUpdateProvider")
		if err != nil {
			return err
		}
		method := jni.GetStaticMethodID(env, provider, "install", "(Landroid/content/Context;Ljava/lang/String;)Z")
		opened, err := jni.CallStaticBooleanMethod(env, provider, method, jni.Value(ctx), jni.Value(jni.JavaString(env, filepath.Base(path))))
		if err != nil {
			return err
		}
		if !opened {
			return errors.New("请在系统设置中允许本应用安装软件，然后返回并再次点击安装")
		}
		return nil
	})
}
