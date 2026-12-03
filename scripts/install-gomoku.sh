#!/bin/bash
DATA_DOWNLOAD_URL="http://8.130.167.86:8080/api/ikatago/resources/download/gomoku-all"

OS_NAME=$(cat /etc/os-release | grep "PRETTY_NAME" | sed 's/PRETTY_NAME="\(.*\)"/\1/g' | tr '[:upper:]' '[:lower:]')

GPU_NAME=$(nvidia-smi -q | grep "Product Name" | head -n 1 | cut -d":" -f2 | xargs)
if [[ "$GPU_NAME" == *"2080 Ti"* ]]
then
    GPU_NAME="2080Ti"
elif [[ "$GPU_NAME" == *"V100"* ]]
then
    GPU_NAME="v100"
elif [[ "$GPU_NAME" == *"RTX 3090"* ]]
then
    GPU_NAME="3090"
elif [[ "$GPU_NAME" == *"A100"* ]]
then
    GPU_NAME="A100"
fi

if [ -f /usr/local/cuda/version.txt  ]
then
    CUDA_VERSION=$(cat /usr/local/cuda/version.txt | sed "s/CUDA Version \(.*\)\..*$/\1/g")
else
    CUDA_VERSION=$(nvidia-smi -q | grep "CUDA Version" | sed "s/^CUDA Version.*:[^0-9]*\(.*\)\.\(.*\)\.*$/\1.\2/g")
fi

GPU_NUM=$(($(nvidia-smi -q | grep "Attached GPUs" | cut -d':' -f2)))
echo "System Env: " $ENV_NAME
echo "GPU Info: " $GPU_NAME x $GPU_NUM
BACKEND=$1
if [ "$BACKEND" == "AUTO" ]
then
    BACKEND="CUDA"
fi
if [ "$BACKEND" == "" ]
then
    BACKEND="CUDA"
fi
BACKEND=$1
if [ "$BACKEND" == "AUTO" ]
then
    BACKEND="CUDA"
fi
if [ "$BACKEND" == "" ]
then
    BACKEND="CUDA"
fi
SEARCH_THREAD_NUM=$2
if [ "$SEARCH_THREAD_NUM" == "AUTO" ]
then
    SEARCH_THREAD_NUM=""
fi
echo "USING BACKEND: $BACKEND"
update_file() {
    FILE_PATH=$1
    FILE_URL=$2
    TARGET_MD5=$3
    SHOULD_UPDATE=0
    if [ ! -f $FILE_PATH ]
    then
        SHOULD_UPDATE=1
    fi
    if [ $SHOULD_UPDATE -eq 0 ] && [ "$TARGET_MD5" != "" ]
    then
        #check md5
        MD5=`md5sum $FILE_PATH | cut -d' ' -f1`
        if [ "$MD5" != "$TARGET_MD5" ]
        then
            SHOULD_UPDATE=1
        fi
    fi
    if [ $SHOULD_UPDATE -eq 1 ]
    then
        rm -rf $FILE_PATH.downloading
        wget -q $FILE_URL -O $FILE_PATH.downloading -o /dev/null
        if [ $? -ne 0 ]
        then
            return -1
        fi
        rm -rf $FILE_PATH
        mv $FILE_PATH.downloading $FILE_PATH
    fi
}
mkdir -p ./resources
echo "Downloading engines..."
update_file ./resources/gomoku-$BACKEND.zip $DATA_DOWNLOAD_URL/gomoku-$BACKEND.zip
if [ $? -ne 0 ]
then
    echo "Failed to download the engines."
    exit -1
fi

echo "Downloading weights..."
update_file ./resources/gomoku-weights.zip $DATA_DOWNLOAD_URL/gomoku-weights.zip
if [ $? -ne 0 ]
then
    echo "Failed to download the weights."
    exit -1
fi

echo "Downloading work..."
update_file ./resources/gomoku-work.zip $DATA_DOWNLOAD_URL/gomoku-work.zip
if [ $? -ne 0 ]
then
    echo "Failed to download the work."
    exit -1
fi
echo "Download done"
echo "Installing..."

cd ./resources 
echo "Installing weights..."
rm -rf gomoku-weights && unzip gomoku-weights.zip >/dev/null 2>&1
echo "Installing engines..."
rm -rf gomoku-$BACKEND && unzip gomoku-$BACKEND.zip  >/dev/null 2>&1
echo "Installing others..."
rm -rf gomoku-work && unzip gomoku-work.zip >/dev/null 2>&1
cd -
rm -rf work
mv ./resources/gomoku-work ./work
mkdir -p ./work/data
mv ./resources/gomoku-weights ./work/data/weights

mkdir -p ./work/data/configs
rm -rf ./work/data/configs/default_gtp.cfg
mv ./work/default_gtp.cfg ./work/data/configs/default_gtp.cfg
if [ "$SEARCH_THREAD_NUM" == "" ]
then
    SEARCH_THREAD_NUM=$(($GPU_NUM * 48))
fi
echo "Using Thread Num: $SEARCH_THREAD_NUM"
USE_GPUS=$(seq 0 $((GPU_NUM-1)) | tr '\n' ',' | sed 's/,$//g')
echo "Using GPUS: $USE_GPUS"
if [ "$BACKEND" == "OPENCL" ]
then
    BACKEND_LOWERCASE="opencl"
fi
if [ "$BACKEND" == "CUDA" ]
then
    BACKEND_LOWERCASE="cuda"
fi
if [ "$BACKEND" == "TENSORRT" ]
then
    BACKEND_LOWERCASE="trt"
fi
target_file=./work/config/conf.yaml
sed -i 's/\$\$USE_GPUS\$\$/'$USE_GPUS'/' $target_file
sed -i 's/\$\$SEARCH_THREAD_NUM\$\$/'$SEARCH_THREAD_NUM'/' $target_file
sed -i 's/\$\$BACKEND\$\$/'$BACKEND_LOWERCASE'/' $target_file
OS_VERSION=$(cat /etc/os-release | grep "^VERSION_ID=" | sed 's/VERSION_ID="\(.*\)"/\1/g' | tr -d [.])
if [ "$BACKEND" == "TENSORRT" ]
then
    #install tensorrt
    apt-key adv --fetch-keys https://ikatago-resources.oss-cn-beijing.aliyuncs.com/all/7fa2af80.pub
    #echo "deb http://developer.download.nvidia.com/compute/cuda/repos/ubuntu${OS_VERSION}/x86_64 /" > /etc/apt/sources.list.d/cuda.list
    #echo "deb http://developer.download.nvidia.com/compute/machine-learning/repos/ubuntu${OS_VERSION}/x86_64 /" > /etc/apt/sources.list.d/cuda_learn.list
    echo "deb https://mirrors.aliyun.com/nvidia-cuda/ubuntu${OS_VERSION}/x86_64 /" > /etc/apt/sources.list.d/cuda.list
    apt update
    apt-get install -y libnvinfer8=8.2.0-1+cuda11.4
fi

mkdir -p ./work/data/bins
mv ./resources/gomoku-$BACKEND ./work/data/bins/gomoku

chmod +x ./work/*.sh
chmod +x ./work/ikatago-server

echo "Install Successfully, now you can run the ikatago-server"
