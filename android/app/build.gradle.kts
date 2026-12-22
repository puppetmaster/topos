// Application Android de topo : l'éditeur (croquis serve, binaire Go embarqué) dans une WebView.
// Le binaire est attendu dans src/main/jniLibs/arm64-v8a/libtopo.so (voir README.md et native-libs.sh) :
// le nommer « lib….so » est ce qui permet à Android de l'installer comme fichier exécutable.
plugins {
    id("com.android.application")
}

val keystore = System.getenv("TOPO_KEYSTORE")
// ABI de l'APK : arm64-v8a (téléphones, APK publié) ; x86_64 pour l'émulateur des essais de la CI
val abi = System.getenv("TOPO_ABI") ?: "arm64-v8a"

android {
    namespace = "fr.topos.app"
    compileSdk = 35

    defaultConfig {
        applicationId = "fr.topos.app"
        minSdk = 30 // Android 11 : accès à tous les fichiers (MANAGE_EXTERNAL_STORAGE)
        targetSdk = 35
        versionCode = (System.getenv("TOPO_VERSION_CODE") ?: "1").toInt()
        versionName = System.getenv("TOPO_VERSION") ?: "dev"
        ndk { abiFilters += abi }
    }

    signingConfigs {
        // clé de publication fournie par la CI (secrets) ; sans elle, la clé de débogage :
        // une mise à jour exige alors de désinstaller l'application d'abord
        if (keystore != null) {
            create("release") {
                storeFile = file(keystore)
                storePassword = System.getenv("TOPO_KEYSTORE_PASSWORD")
                keyAlias = System.getenv("TOPO_KEY_ALIAS")
                keyPassword = System.getenv("TOPO_KEY_PASSWORD")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = false
            signingConfig = if (keystore != null) signingConfigs.getByName("release") else signingConfigs.getByName("debug")
        }
    }

    // le binaire doit être extrait sur le disque à l'installation pour pouvoir être exécuté
    packaging { jniLibs { useLegacyPackaging = true } }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}
